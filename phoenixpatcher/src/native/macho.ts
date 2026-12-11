import { type Bytes, text, view } from "../shared/binary.ts";
import type { CodeRange } from "./image.ts";

// S_ZEROFILL, S_GB_ZEROFILL and S_THREAD_LOCAL_ZEROFILL have no file contents.
const zeroFillTypes = new Set([0x1, 0xc, 0x12]);

export function readMachO(bytes: Bytes) {
    const data = view(bytes);
    if (data.byteLength < 32 || data.getUint32(0, true) !== 0xfeedfacf) {
        throw new Error("Expected a 64-bit Mach-O executable.");
    }

    function name(offset: number) {
        const field = bytes.subarray(offset, offset + 16);
        const end = field.indexOf(0);
        return text.decode(end < 0 ? field : field.subarray(0, end));
    }

    const segments: { name: string; address: number; executable: boolean; bytes: Bytes }[] = [];
    const sections = new Map<string, { address: number; bytes: Bytes; executable: boolean }>();
    let functionStarts: Bytes | undefined;
    let pointerFormat: number | undefined;
    let textBase = 0;

    let command = 32;
    for (let index = data.getUint32(16, true); index > 0; index--) {
        const type = data.getUint32(command, true);
        const size = data.getUint32(command + 4, true);
        if (size < 8 || command + size > bytes.length) {
            throw new Error("Invalid Mach-O load command.");
        }
        if (type === 0x19) {
            const segment = name(command + 8);
            const address = Number(data.getBigUint64(command + 24, true));
            const offset = Number(data.getBigUint64(command + 40, true));
            const fileSize = Number(data.getBigUint64(command + 48, true));
            const executable = (data.getUint32(command + 60, true) & 4) !== 0;
            if (offset + fileSize > bytes.length) {
                throw new Error("Mach-O segment is outside the file.");
            }
            if (segment === "__TEXT") {
                textBase = address;
            }
            if (fileSize && segment !== "__LINKEDIT") {
                segments.push({ name: segment, address, executable, bytes: bytes.subarray(offset, offset + fileSize) });
            }
            for (let section = 0; section < data.getUint32(command + 64, true); section++) {
                const header = command + 72 + section * 80;
                const flags = data.getUint32(header + 64, true);
                if (zeroFillTypes.has(flags & 0xff)) {
                    continue;
                }
                const sectionOffset = data.getUint32(header + 48, true);
                const sectionSize = Number(data.getBigUint64(header + 40, true));
                if (sectionOffset + sectionSize > bytes.length) {
                    throw new Error("Mach-O section is outside the file.");
                }
                sections.set(name(header + 16) + "," + name(header), {
                    address: Number(data.getBigUint64(header + 32, true)),
                    executable: (flags & 0x80000400) !== 0,
                    bytes: bytes.subarray(sectionOffset, sectionOffset + sectionSize)
                });
            }
        } else if (type === 0x26) {
            const offset = data.getUint32(command + 8, true);
            functionStarts = bytes.subarray(offset, offset + data.getUint32(command + 12, true));
        } else if (type === 0x80000034) {
            const fixups = data.getUint32(command + 8, true);
            const starts = fixups + data.getUint32(fixups + 4, true);
            for (let segment = 0; segment < data.getUint32(starts, true); segment++) {
                const offset = data.getUint32(starts + 4 + segment * 4, true);
                if (offset) {
                    pointerFormat = data.getUint16(starts + offset + 6, true);
                }
            }
        }
        command += size;
    }

    if (pointerFormat !== undefined && pointerFormat !== 2 && pointerFormat !== 6) {
        throw new Error("Unsupported Mach-O chained pointer format " + pointerFormat + ".");
    }

    function section(name: string, executable = false) {
        const entry = sections.get(name);
        if (!entry || !entry.bytes.length || (executable && !entry.executable)) {
            throw new Error(`Missing Mach-O section ${name}.`);
        }
        return { address: entry.address, bytes: entry.bytes };
    }

    function decodePointer(value: bigint) {
        if (pointerFormat === undefined) {
            return Number(value);
        }
        // Chained rebases keep the target in the low 36 bits and the top byte in bits 36 to 43.
        if (value >> 63n) {
            return -1;
        }
        const target = Number(value & 0xfffffffffn) + Number((value >> 36n) & 0xffn) * 2 ** 56;
        return pointerFormat === 6 ? textBase + target : target;
    }

    function functionLookup(code: { address: number; bytes: Bytes }) {
        if (!functionStarts) {
            throw new Error("Phoenix host patching requires Mach-O function starts.");
        }
        const starts: number[] = [];
        let address = textBase;
        for (let offset = 0; offset < functionStarts.length && functionStarts[offset];) {
            let delta = 0;
            let shift = 0;
            let byte;
            do {
                byte = functionStarts[offset++];
                delta += (byte & 0x7f) * 2 ** shift;
                shift += 7;
            } while (byte & 0x80);
            address += delta;
            starts.push(address);
        }
        const codeEnd = code.address + code.bytes.length;

        return (reference: CodeRange, patchSize = 0) => {
            let low = 0;
            let high = starts.length;
            while (low < high) {
                const middle = Math.floor((low + high) / 2);
                if (starts[middle] <= reference.start) {
                    low = middle + 1;
                } else {
                    high = middle;
                }
            }

            const index = low - 1;
            if (index < 0) {
                throw new Error("Phoenix host experiment reference has no function boundary.");
            }
            const start = starts[index];
            const end = Math.min(starts[index + 1] ?? codeEnd, codeEnd);
            if (start < code.address || reference.end > end || start + patchSize > end) {
                throw new Error("Phoenix host experiment reference is outside a patchable function.");
            }
            return { start, end };
        };
    }

    return {
        machine: data.getUint32(4, true),
        is64Bit: true,
        section,
        decodePointer,
        functionLookup,
        dataSegments: segments
            .filter(segment => !segment.executable)
            .map(segment => ({ address: segment.address, bytes: segment.bytes }))
    };
}
