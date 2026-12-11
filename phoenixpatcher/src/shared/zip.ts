import { type Bytes, concat, text, utf8, view } from "./binary.ts";

export interface Entry {
    name: string;
    method: number;
    crc: number;
    size: number;
    body: Blob;
    unixMode?: number;
}

export async function readZip(file: Blob): Promise<Entry[]> {
    // Android APKs use a ZIP32 central directory without an archive comment.
    const end = new DataView(await file.slice(-22).arrayBuffer());
    if (end.getUint32(0, true) !== 0x06054b50) {
        throw new Error("Invalid APK central directory.");
    }
    const directoryOffset = end.getUint32(16, true);
    const directory = new Uint8Array(
        await file.slice(directoryOffset, directoryOffset + end.getUint32(12, true)).arrayBuffer()
    );
    const data = view(directory);
    const entries: Entry[] = [];
    let windowStart = -1;
    let window = new DataView(new ArrayBuffer(0));
    for (let pos = 0; pos < directory.length;) {
        if (data.getUint32(pos, true) !== 0x02014b50) {
            throw new Error("Invalid APK entry.");
        }
        const nameSize = data.getUint16(pos + 28, true);
        const name = text.decode(directory.subarray(pos + 46, pos + 46 + nameSize));
        const local = data.getUint32(pos + 42, true);
        if (local < windowStart || local + 30 > windowStart + window.byteLength) {
            windowStart = local;
            window = new DataView(await file.slice(local, local + 65536).arrayBuffer());
        }
        const header = local - windowStart;
        if (window.getUint32(header, true) !== 0x04034b50) {
            throw new Error("Invalid local APK entry.");
        }
        const start = local + 30 + window.getUint16(header + 26, true) + window.getUint16(header + 28, true);
        entries.push({
            name,
            method: data.getUint16(pos + 10, true),
            crc: data.getUint32(pos + 16, true),
            size: data.getUint32(pos + 24, true),
            body: file.slice(start, start + data.getUint32(pos + 20, true))
        });
        pos += 46 + nameSize + data.getUint16(pos + 30, true) + data.getUint16(pos + 32, true);
    }
    return entries;
}

export async function unpack(entry: Entry): Promise<Bytes> {
    if (entry.method === 0) {
        return new Uint8Array(await entry.body.arrayBuffer());
    }
    if (entry.method !== 8) {
        throw new Error("Unsupported ZIP compression method.");
    }
    const stream = entry.body.stream().pipeThrough(new DecompressionStream("deflate-raw"));
    return new Uint8Array(await new Response(stream).arrayBuffer());
}

const crcTable = Uint32Array.from({ length: 256 }, (_, index) => {
    let value = index;
    for (let bit = 0; bit < 8; bit++) {
        value = (value >>> 1) ^ (value & 1 ? 0xedb88320 : 0);
    }
    return value;
});

const crcTables = [crcTable];
for (let index = 1; index < 4; index++) {
    crcTables.push(crcTables[index - 1].map(value => (value >>> 8) ^ crcTable[value & 255]));
}
const [, crcTable1, crcTable2, crcTable3] = crcTables;

function updateCrc(crc: number, bytes: Bytes) {
    const data = view(bytes);
    let offset = 0;
    for (; offset <= bytes.length - 4; offset += 4) {
        const word = crc ^ data.getUint32(offset, true);
        crc =
            crcTable3[word & 255] ^
            crcTable2[(word >>> 8) & 255] ^
            crcTable1[(word >>> 16) & 255] ^
            crcTable[word >>> 24];
    }
    for (; offset < bytes.length; offset++) {
        crc = (crc >>> 8) ^ crcTable[(crc ^ bytes[offset]) & 255];
    }
    return crc;
}

export async function storeFile(name: string, file: ReadableStream<Bytes>, unixMode: number): Promise<Entry> {
    const parts: Blob[] = [];
    let chunks: Bytes[] = [];
    let buffered = 0;
    let crc = 0xffffffff;

    for await (const chunk of file) {
        crc = updateCrc(crc, chunk);
        chunks.push(chunk);
        buffered += chunk.length;
        if (buffered >= 4 * 1024 * 1024) {
            // Move batches into Blob storage instead of holding a whole file's chunks on the JS heap.
            parts.push(new Blob(chunks));
            chunks = [];
            buffered = 0;
        }
    }
    if (chunks.length) {
        parts.push(new Blob(chunks));
    }
    const body = new Blob(parts);
    return { name, method: 0, crc: (crc ^ 0xffffffff) >>> 0, size: body.size, body, unixMode };
}

export async function compressFile(
    name: string,
    file: ReadableStream<Bytes>,
    unixMode: number,
    onProgress?: (bytesRead: number) => void
): Promise<Entry> {
    let crc = 0xffffffff;
    let bytesRead = 0;
    const checksummed = file.pipeThrough(
        new TransformStream<Bytes, Bytes>({
            transform(chunk, controller) {
                crc = updateCrc(crc, chunk);
                bytesRead += chunk.length;
                onProgress?.(bytesRead);
                controller.enqueue(chunk);
            }
        })
    );
    const compressed = checksummed.pipeThrough(new CompressionStream("deflate-raw"));
    // Chromium can fail to buffer a large stream as a Blob when temporary disk space is low.
    const chunks: Bytes[] = [];
    for await (const chunk of compressed) {
        chunks.push(chunk);
    }
    const body = new Blob(chunks);
    return { name, method: 8, crc: (crc ^ 0xffffffff) >>> 0, size: bytesRead, body, unixMode };
}

export async function replaceEntry(entry: Entry, bytes: Bytes, compress: boolean) {
    entry.crc = (updateCrc(0xffffffff, bytes) ^ 0xffffffff) >>> 0;
    entry.size = bytes.length;
    entry.method = compress ? 8 : 0;
    entry.body = new Blob([bytes]);
    if (compress) {
        const stream = entry.body.stream().pipeThrough(new CompressionStream("deflate-raw"));
        entry.body = await new Response(stream).blob();
    }
}

export function pack(entries: Entry[]) {
    const files: BlobPart[] = [];
    const central: Bytes[] = [];
    let offset = 0;
    for (const entry of entries) {
        const name = utf8.encode(entry.name);
        const local = new Uint8Array(30);
        const header = view(local);
        header.setUint32(0, 0x04034b50, true);
        header.setUint16(4, 20, true);
        header.setUint16(6, 0x800, true);
        header.setUint16(8, entry.method, true);
        header.setUint16(12, 0x21, true);
        header.setUint32(14, entry.crc, true);
        header.setUint32(18, entry.body.size, true);
        header.setUint32(22, entry.size, true);
        header.setUint16(26, name.length, true);
        const record = new Uint8Array(46);
        const info = view(record);
        info.setUint32(0, 0x02014b50, true);
        info.setUint16(4, entry.unixMode === undefined ? 20 : 0x0314, true);
        if (entry.unixMode !== undefined) {
            info.setUint32(38, entry.unixMode << 16, true);
        }
        record.set(local.subarray(4, 28), 6);
        info.setUint32(42, offset, true);
        central.push(concat(record, name));

        let extra = new Uint8Array(0);
        if (entry.method === 0) {
            const alignment = entry.name.endsWith(".so") ? 16384 : 4;
            const start = offset + local.length + name.length;
            if (start % alignment) {
                const padding = (alignment - ((start + 6) % alignment)) % alignment;
                extra = new Uint8Array(6 + padding);
                const field = view(extra);
                field.setUint16(0, 0xd935, true);
                field.setUint16(2, 2 + padding, true);
                field.setUint16(4, alignment, true);
            }
        }
        header.setUint16(28, extra.length, true);
        const prefix = concat(local, name, extra);
        files.push(prefix, entry.body);
        offset += prefix.length + entry.body.size;
    }
    const directory = new Blob(central);
    if (
        entries.length >= 0xffff ||
        offset + directory.size >= 0xffffffff ||
        entries.some(entry => entry.size >= 0xffffffff)
    ) {
        throw new Error("Archive exceeds the ZIP32 size limit.");
    }
    const end = new Uint8Array(22);
    const data = view(end);
    data.setUint32(0, 0x06054b50, true);
    data.setUint16(8, entries.length, true);
    data.setUint16(10, entries.length, true);
    data.setUint32(12, directory.size, true);
    data.setUint32(16, offset, true);
    return { files: new Blob(files), directory, end };
}
