import { createWriteStream } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { dirname, join } from "node:path";
import { pipeline } from "node:stream/promises";

import type { Progress } from "../../src/shared/progress.ts";
import { publishFile } from "./output.ts";
import { trackBytes } from "./progress.ts";

export async function writeArchive(
    archive: Blob,
    destination: string,
    force: boolean,
    status: string,
    onProgress: (progress: Progress) => void
) {
    const directory = await mkdtemp(join(dirname(destination), ".discord-phoenix-"));
    try {
        const staging = join(directory, "archive");
        const stream = archive
            .stream()
            .pipeThrough(trackBytes(completed => onProgress({ status, completed, total: archive.size })));
        await pipeline(stream, createWriteStream(staging));
        await publishFile(staging, destination, force);
    } finally {
        await rm(directory, { recursive: true, force: true });
    }
}
