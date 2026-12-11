import { view } from "../shared/binary.ts";
import type { CodeRange, MappedSection } from "./image.ts";

function literalLoad(code: DataView, offset: number) {
    const instruction = code.getUint16(offset, true);
    if ((instruction & 0xf800) === 0x4800) {
        return { register: (instruction >>> 8) & 7, displacement: (instruction & 0xff) * 4, size: 2 };
    }
    if ((instruction & 0xff7f) === 0xf85f && offset + 4 <= code.byteLength) {
        const next = code.getUint16(offset + 2, true);
        const immediate = next & 0xfff;
        return { register: next >>> 12, displacement: instruction & 0x80 ? immediate : -immediate, size: 4 };
    }
}

// These Thumb instructions can occur between the literal load and ADD Rd, PC.
function preservesLiteral(instruction: number, register: number) {
    if ((instruction & 0xf800) === 0x9000) {
        return true; // STR Rt, [SP, #imm]
    }
    if ((instruction & 0xf800) === 0xa800 || (instruction & 0xf800) === 0x2000) {
        return ((instruction >>> 8) & 7) !== register; // ADD Rd, SP, #imm or MOVS Rd, #imm
    }
    return false;
}

export function* thumbReferences({ address, bytes }: MappedSection, slots: Set<number>) {
    const code = view(bytes);
    for (let offset = 0; offset <= code.byteLength - 2; offset += 2) {
        const load = literalLoad(code, offset);
        if (!load || load.register >= 13) {
            continue;
        }
        const pc = address + offset + 4;
        const literal = pc - (pc % 4) + load.displacement - address;
        if (literal < 0 || literal > code.byteLength - 4) {
            continue;
        }
        const displacement = code.getInt32(literal, true);
        const addPC = 0x4478 | ((load.register & 8) << 4) | (load.register & 7);
        for (let next = offset + load.size; next <= code.byteLength - 2; next += 2) {
            const instruction = code.getUint16(next, true);
            if (instruction === addPC && slots.has(address + next + 4 + displacement)) {
                yield { start: address + offset, end: address + next + 2 };
                break;
            }
            if (!preservesLiteral(instruction, load.register)) {
                break;
            }
        }
    }
}

function thumbFallthroughSize(code: DataView, offset: number, end: number) {
    const first = code.getUint16(offset, true);
    if (first >= 0xe800) {
        if (offset + 4 > end) {
            return 0;
        }
        const second = code.getUint16(offset + 2, true);
        const immediateData = (first & 0xf800) === 0xf000 && second < 0x8000 && (second & 0x0f00) !== 0x0f00;
        const literalLoad = (first & 0xff7f) === 0xf85f && second < 0xf000;
        const push = first === 0xe92d && second < 0x8000;
        return immediateData || literalLoad || push ? 4 : 0;
    }

    const registerData = (first & 0xfc00) === 0x4400 && first < 0x4700 && (first & 0x0087) !== 0x0087;
    const memory = first >= 0x4800 && first < 0xb000;
    const adjustStack = (first & 0xff00) === 0xb000;
    const push = (first & 0xfe00) === 0xb400;
    return first < 0x4400 || registerData || memory || adjustStack || push ? 2 : 0;
}

function reachesReference(code: DataView, entry: number, referenceStart: number) {
    const pending = [entry];
    const visited = new Set<number>();
    while (pending.length) {
        const offset = pending.pop()!;
        if (offset === referenceStart) {
            return true;
        }
        if (offset < entry || offset > referenceStart || visited.has(offset)) {
            continue;
        }
        visited.add(offset);

        // Only follow local conditional branches or instructions known to fall through.
        const first = code.getUint16(offset, true);
        if (first >= 0xd000 && first < 0xde00) {
            const displacement = ((first << 24) >> 24) * 2;
            pending.push(offset + 2, offset + 4 + displacement);
        } else if ((first & 0xff00) === 0xbf00 && (first & 15) !== 0) {
            // Step over the entire IT block so the literal load cannot be conditional.
            let next = offset + 2;
            let mask = first & 15;
            while (mask && next < referenceStart) {
                const size = thumbFallthroughSize(code, next, referenceStart);
                if (!size) {
                    break;
                }
                next += size;
                mask = (mask << 1) & 15;
            }
            if (!mask) {
                pending.push(next);
            }
        } else {
            const size = thumbFallthroughSize(code, offset, referenceStart);
            if (size) {
                pending.push(offset + size);
            }
        }
    }
    return false;
}

export function thumbFunctionLookup(table: MappedSection, text: MappedSection) {
    const entries = view(table.bytes);
    const code = view(text.bytes);
    const entrySize = 8;
    if (entries.byteLength % entrySize !== 0) {
        throw new Error("Truncated Phoenix host .ARM.exidx.");
    }
    const count = entries.byteLength / entrySize;

    function startAt(index: number) {
        const offset = index * entrySize;
        const displacement = (entries.getUint32(offset, true) << 1) >> 1;
        return table.address + offset + displacement - text.address;
    }

    return (addresses: CodeRange, patchSize: number) => {
        const reference = {
            start: addresses.start - text.address,
            end: addresses.end - text.address
        };
        let low = 0;
        let high = count;
        while (low < high) {
            const middle = Math.floor((low + high) / 2);
            if (startAt(middle) <= reference.start) {
                low = middle + 1;
            } else {
                high = middle;
            }
        }

        const start = low > 0 ? startAt(low - 1) : -1;
        const end = low < count ? startAt(low) : code.byteLength;
        if (start < 0 || start > reference.start || reference.end > end || end > code.byteLength) {
            throw new Error("Phoenix host experiment reference is outside an ARM32 unwind range.");
        }

        // A merged unwind entry can cover several functions. Only accept the
        // recorded entry itself, with an instruction path from it to the load.
        if (start + patchSize > end || !reachesReference(code, start, reference.start)) {
            throw new Error("Could not verify the ARM32 Phoenix host evaluator at its unwind entry.");
        }
        return start;
    };
}
