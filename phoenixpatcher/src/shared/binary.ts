export type Bytes = Uint8Array<ArrayBuffer>;

export const utf8 = new TextEncoder();
export const text = new TextDecoder("utf-8", { ignoreBOM: true });

export function view(bytes: Bytes) {
    return new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
}

export function* byteSequenceOffsets(bytes: Bytes, sequence: Bytes) {
    if (!sequence.length) {
        return;
    }
    for (let offset = bytes.indexOf(sequence[0]); offset >= 0; offset = bytes.indexOf(sequence[0], offset + 1)) {
        if (sequence.every((byte, index) => bytes[offset + index] === byte)) {
            yield offset;
        }
    }
}

export function concat(...parts: Bytes[]): Bytes {
    const result = new Uint8Array(parts.reduce((total, part) => total + part.length, 0));
    let offset = 0;
    for (const part of parts) {
        result.set(part, offset);
        offset += part.length;
    }
    return result;
}

export function uint32(value: number): Bytes {
    const data = new Uint8Array(4);
    view(data).setUint32(0, value, true);
    return data;
}

export function padded(bytes: Bytes): Bytes {
    return concat(bytes, new Uint8Array((4 - (bytes.length % 4)) % 4));
}
