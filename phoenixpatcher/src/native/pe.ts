import { type Bytes, text, view } from "../shared/binary.ts";
import type { CodeRange } from "./image.ts";

function arm64UnwindOpcodeSize(opcode: number) {
    if (opcode === 0xe0) {
        return 4;
    }
    if (opcode === 0xe7) {
        return 3;
    }
    if ((opcode >= 0xc0 && opcode <= 0xdf) || opcode === 0xe2) {
        return 2;
    }
    if (opcode <= 0xec || opcode === 0xfc) {
        return 1;
    }
    throw new Error("Unsupported ARM64 unwind opcode.");
}

export function readPe(bytes: Bytes) {
    const data = view(bytes);
    if (data.byteLength < 64 || data.getUint16(0, true) !== 0x5a4d) {
        throw new Error("Expected a PE image.");
    }
    const header = data.getUint32(0x3c, true);
    const optional = header + 24;
    if (
        optional + 112 + 16 * 8 > bytes.length ||
        data.getUint32(header, true) !== 0x4550 ||
        data.getUint16(optional, true) !== 0x20b
    ) {
        throw new Error("Expected a 64-bit PE image.");
    }

    const imageBase = Number(data.getBigUint64(optional + 24, true));
    const sectionCount = data.getUint16(header + 6, true);
    const sectionTable = optional + data.getUint16(header + 20, true);
    if (sectionTable + sectionCount * 40 > bytes.length) {
        throw new Error("Invalid PE section table.");
    }

    const sections = Array.from({ length: sectionCount }, (_, index) => {
        const entry = sectionTable + index * 40;
        const name = bytes.subarray(entry, entry + 8);
        const end = name.indexOf(0);
        const rva = data.getUint32(entry + 12, true);
        const offset = data.getUint32(entry + 20, true);
        const size = Math.min(data.getUint32(entry + 8, true), data.getUint32(entry + 16, true));
        if (offset + size > bytes.length) {
            throw new Error("PE section is outside the file.");
        }
        return {
            name: text.decode(end < 0 ? name : name.subarray(0, end)),
            rva,
            address: imageBase + rva,
            executable: (data.getUint32(entry + 36, true) & 0x20000000) !== 0,
            bytes: bytes.subarray(offset, offset + size)
        };
    });

    function section(name: string, executable = false) {
        const entry = sections.find(section => section.name === name);
        if (!entry || !entry.bytes.length || (executable && !entry.executable)) {
            throw new Error(`Missing PE section ${name}.`);
        }
        return { address: entry.address, bytes: entry.bytes };
    }

    function mapped(rva: number, size: number) {
        const entry = sections.find(section => rva >= section.rva && rva + size <= section.rva + section.bytes.length);
        if (!entry) {
            throw new Error("PE data is outside its section.");
        }
        return view(entry.bytes.subarray(rva - entry.rva, rva - entry.rva + size));
    }

    const machine = data.getUint16(header + 4, true);
    const exceptionRva = data.getUint32(optional + 112 + 3 * 8, true);
    const exceptionSize = data.getUint32(optional + 112 + 3 * 8 + 4, true);

    function functionLookup(code: { address: number; bytes: Bytes }) {
        const entrySize = machine === 0xaa64 ? 8 : 12;
        const table = mapped(exceptionRva, exceptionSize);
        const count = Math.floor(exceptionSize / entrySize);
        const codeEnd = code.address + code.bytes.length;

        function beginAt(index: number) {
            return table.getUint32(index * entrySize, true);
        }

        function arm64FunctionLength(unwind: number) {
            const flag = unwind & 3;
            if (flag === 1) {
                return ((unwind >>> 2) & 0x7ff) * 4;
            }
            if (flag !== 0) {
                throw new Error("Cannot patch an ARM64 function fragment or jump island.");
            }

            const header = mapped(unwind, 4).getUint32(0, true);
            if (((header >>> 18) & 3) !== 0) {
                throw new Error("Unsupported ARM64 unwind version.");
            }
            let epilogs = (header >>> 22) & 31;
            let codeWords = header >>> 27;
            let codesRva = unwind + 4;
            if (epilogs === 0 && codeWords === 0) {
                const extended = mapped(codesRva, 4).getUint32(0, true);
                epilogs = extended & 0xffff;
                codeWords = (extended >>> 16) & 0xff;
                codesRva += 4;
            }
            if ((header & (1 << 21)) === 0) {
                codesRva += epilogs * 4;
            }

            // A prologue ending in end_c belongs to a fragment with a parent frame.
            const codes = mapped(codesRva, codeWords * 4);
            for (let offset = 0; offset < codes.byteLength;) {
                const opcode = codes.getUint8(offset);
                if (opcode === 0xe4) {
                    return (header & 0x3ffff) * 4;
                }
                if (opcode === 0xe5) {
                    throw new Error("Cannot patch an ARM64 function fragment.");
                }
                offset += arm64UnwindOpcodeSize(opcode);
            }
            throw new Error("Unterminated ARM64 unwind prologue.");
        }

        // x64 chained unwind info points back to the entry that holds the function's prologue.
        function primaryX64(begin: number, end: number, unwind: number) {
            const visited = new Set<number>();
            while (!visited.has(unwind)) {
                visited.add(unwind);
                const info = mapped(unwind, 4);
                if (info.getUint8(0) >>> 3 !== 4) {
                    return { begin, end };
                }
                const chained = mapped(unwind + 4 + ((info.getUint8(2) + 1) & ~1) * 2, 12);
                begin = chained.getUint32(0, true);
                end = chained.getUint32(4, true);
                unwind = chained.getUint32(8, true);
            }
            throw new Error("Cyclic x64 unwind chain.");
        }

        return (reference: CodeRange, patchSize = 0) => {
            const rva = reference.start - imageBase;
            let low = 0;
            let high = count;
            while (low < high) {
                const middle = Math.floor((low + high) / 2);
                if (beginAt(middle) <= rva) {
                    low = middle + 1;
                } else {
                    high = middle;
                }
            }

            const index = low - 1;
            if (index < 0) {
                throw new Error("Phoenix host experiment reference has no function boundary.");
            }
            let begin = beginAt(index);
            const unwindOrEnd = table.getUint32(index * entrySize + 4, true);
            let end = machine === 0xaa64 ? begin + arm64FunctionLength(unwindOrEnd) : unwindOrEnd;
            if (reference.end - imageBase > end) {
                throw new Error("Phoenix host experiment reference has no function boundary.");
            }
            if (machine === 0x8664) {
                ({ begin, end } = primaryX64(begin, end, table.getUint32(index * entrySize + 8, true)));
            }
            const start = imageBase + begin;
            if (start < code.address || imageBase + end > codeEnd || begin + patchSize > end) {
                throw new Error("Phoenix host experiment reference is outside a patchable function.");
            }
            return { start, end: imageBase + end };
        };
    }

    return {
        machine,
        is64Bit: true,
        section,
        functionLookup,
        dataSegments: sections
            .filter(section => !section.executable && section.bytes.length)
            .map(section => ({ address: section.address, bytes: section.bytes }))
    };
}
