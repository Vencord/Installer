import { patchPhoenixHost } from "../native/host.ts";
import { type Bytes, text } from "../shared/binary.ts";
import type { Progress } from "../shared/progress.ts";
import { compressFile, type Entry, pack, storeFile } from "../shared/zip.ts";
import type { architectures, platforms } from "./download.ts";
import { patchExperimentSettings } from "./experiments/settings.ts";

const executables = {
    linux: ["bin/DiscordDevelopment", "bin/discord-phoenix"],
    osx: ["Discord Development.app/Contents/MacOS/Discord Development", "Discord Phoenix.app/Contents/MacOS/Discord"],
    win: ["DiscordDevelopment.exe", "Discord.exe"]
};

const hostAbi = {
    x64: "x86_64",
    arm64: "arm64-v8a"
};

export interface DesktopPatchOptions {
    experiments?: boolean;
    onProgress?: (progress: Progress) => void;
    onWarning?: (message: string) => void;
}

function readTar(reader: ReadableStreamDefaultReader<Bytes>) {
    let remaining: Bytes | undefined;

    async function readChunk(size: number) {
        while (!remaining?.length) {
            const { done, value } = await reader.read();
            if (done) {
                throw new Error("Incomplete desktop tar archive.");
            }
            remaining = value;
        }
        if (remaining.length <= size) {
            const chunk = remaining;
            remaining = undefined;
            return chunk;
        }
        const chunk = remaining.subarray(0, size);
        remaining = remaining.subarray(chunk.length);
        return chunk;
    }

    async function readBytes(size: number) {
        const bytes = new Uint8Array(size);
        let offset = 0;
        while (offset < size) {
            const chunk = await readChunk(size - offset);
            bytes.set(chunk, offset);
            offset += chunk.length;
        }
        return bytes;
    }

    async function skip(size: number) {
        while (size > 0) {
            const chunk = await readChunk(size);
            size -= chunk.length;
        }
    }

    function stream(size: number) {
        return new ReadableStream<Bytes>(
            {
                async pull(controller) {
                    if (size > 0) {
                        const chunk = await readChunk(size);
                        controller.enqueue(chunk);
                        size -= chunk.length;
                    }
                    if (size === 0) {
                        controller.close();
                    }
                }
            },
            { highWaterMark: 0 }
        );
    }

    return { readBytes, skip, stream };
}

function stringField(bytes: Uint8Array) {
    const end = bytes.indexOf(0);
    return text.decode(end < 0 ? bytes : bytes.subarray(0, end));
}

function octalField(bytes: Uint8Array) {
    const field = stringField(bytes).trim();
    if (!/^[0-7]+$/.test(field)) {
        throw new Error("Invalid number in the desktop tar header.");
    }
    return parseInt(field, 8);
}

export async function* desktopFiles(
    tar: Blob | ReadableStream<Bytes>,
    platform: keyof typeof platforms,
    arch: keyof typeof architectures,
    { experiments = true, onProgress, onWarning }: DesktopPatchOptions = {}
) {
    const executablePaths = executables[platform];
    const names = new Set<string>();
    const total = tar instanceof Blob ? tar.size : 0;
    const reader = (tar instanceof Blob ? tar.stream() : tar).getReader();
    const input = readTar(reader);
    let longName: string | undefined;
    let offset = 0;
    try {
        while (true) {
            const header = await input.readBytes(512);
            if (header.every(byte => byte === 0)) {
                break;
            }
            const checksum = octalField(header.subarray(148, 156));
            header.fill(32, 148, 156);
            if (header.reduce((sum, byte) => sum + byte, 0) !== checksum) {
                throw new Error("Invalid desktop tar header checksum.");
            }

            const size = octalField(header.subarray(124, 136));
            const padding = (512 - (size % 512)) % 512;
            const start = offset + 512;
            offset = start + size + padding;
            const type = header[156];
            if (type === 0x4c) {
                // Discord uses GNU long-name records for paths inside the macOS bundle.
                longName = stringField(await input.readBytes(size));
                await input.skip(padding);
                continue;
            }
            const path = longName ?? stringField(header.subarray(0, 100));
            longName = undefined;
            if (path === "delta_manifest.json") {
                await input.skip(size + padding);
                continue;
            }
            if ((type !== 0 && type !== 0x30) || !path.startsWith("files/")) {
                throw new Error(`Unexpected desktop tar entry: ${path}`);
            }
            const name = path.slice("files/".length);
            const parts = name.split("/");
            if (parts.some(part => !part || part === "." || part === "..") || /[\\:\0]/.test(name) || names.has(name)) {
                throw new Error(`Invalid or duplicate desktop file: ${name}`);
            }
            names.add(name);

            let file: ReadableStream<Bytes>;
            if (executablePaths.includes(name)) {
                onProgress?.({ status: `Patching ${name}`, completed: start, total });
                const bytes = await input.readBytes(size);
                patchPhoenixHost(bytes, hostAbi[arch]);
                if (experiments) {
                    onProgress?.({ status: "Patching Experiments settings…", completed: start, total });
                    try {
                        patchExperimentSettings(bytes);
                    } catch (error) {
                        const reason = error instanceof Error ? error.message : String(error);
                        onWarning?.(`Could not enable Experiments in ${name}. ${reason}`);
                    }
                }
                let position = 0;
                file = new ReadableStream({
                    pull(controller) {
                        const chunk = bytes.subarray(position, position + 64 * 1024);
                        controller.enqueue(chunk);
                        position += chunk.length;
                        if (position === bytes.length) {
                            controller.close();
                        }
                    }
                });
            } else {
                file = input.stream(size);
            }
            const permissions = octalField(header.subarray(100, 108)) & 0o777;
            yield { name, file, permissions, start };
            await input.skip(padding);
        }
        if (!executablePaths.some(path => names.has(path))) {
            throw new Error(`The archive is missing ${executablePaths.join(" or ")}.`);
        }
        // Consume any trailing tar padding so a failed download still rejects the build.
        let trailing = await reader.read();
        while (!trailing.done) {
            trailing = await reader.read();
        }
    } finally {
        await reader.cancel().catch(() => undefined);
        reader.releaseLock();
    }
}

export async function desktopZip(
    tar: Blob | ReadableStream<Bytes>,
    platform: keyof typeof platforms,
    arch: keyof typeof architectures,
    { compress = true, ...options }: DesktopPatchOptions & { compress?: boolean } = {}
) {
    const { onProgress } = options;
    const entries: Entry[] = [];
    const total = tar instanceof Blob ? tar.size : 0;
    for await (const { name, file, permissions, start } of desktopFiles(tar, platform, arch, options)) {
        const status = compress ? `Compressing ${name}` : `Adding ${name} to the ZIP`;
        onProgress?.({ status, completed: start, total });
        const unixMode = 0o100000 | permissions;
        if (!compress) {
            entries.push(await storeFile(name, file, unixMode));
            continue;
        }
        entries.push(
            await compressFile(name, file, unixMode, bytesRead => {
                onProgress?.({ status, completed: start + bytesRead, total });
            })
        );
    }
    onProgress?.({ status: "Finalizing the ZIP…", completed: total, total });
    const { files, directory, end } = pack(entries);
    return new Blob([files, directory, end], { type: "application/zip" });
}
