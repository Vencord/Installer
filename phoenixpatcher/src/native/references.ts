import { view } from "../shared/binary.ts";
import type { MappedSection } from "./image.ts";

export function arm64PcRelativeAddress(instruction: number, pc: number) {
    const immediate = ((instruction >>> 5) & 0x7ffff) * 4 + ((instruction >>> 29) & 3);
    const displacement = (immediate << 11) >> 11;
    return instruction >>> 31 ? pc - (pc % 4096) + displacement * 4096 : pc + displacement;
}

export function* arm64References({ address, bytes }: MappedSection, slots: Set<number>) {
    const code = view(bytes);
    for (let offset = 0; offset <= code.byteLength - 8; offset += 4) {
        const instruction = code.getUint32(offset, true);
        if ((instruction & 0x9f000000) >>> 0 !== 0x90000000) {
            continue;
        }

        // ADRP forms the page address. A nearby ADD or LDR supplies the offset.
        const pc = address + offset;
        const page = arm64PcRelativeAddress(instruction, pc);
        const register = instruction & 31;
        const end = Math.min(offset + 16, code.byteLength - 4);
        for (let next = offset + 4; next <= end; next += 4) {
            const partner = code.getUint32(next, true);
            if (((partner >>> 5) & 31) !== register) {
                continue;
            }

            const displacement = (partner >>> 10) & 0xfff;
            const opcode = (partner & 0xffc00000) >>> 0;
            const target = page + (opcode === 0xf9400000 ? displacement * 8 : displacement);
            if ((opcode === 0x91000000 || opcode === 0xf9400000) && slots.has(target)) {
                yield { start: pc, end: address + next + 4, target };
                break;
            }
        }
    }
}

export function* x64References({ address, bytes }: MappedSection, slots: Set<number>) {
    const code = view(bytes);
    for (const opcode of [0x8b, 0x8d]) {
        for (
            let index = bytes.indexOf(opcode, 1);
            index >= 0 && index <= bytes.length - 6;
            index = bytes.indexOf(opcode, index + 1)
        ) {
            const prefix = bytes[index - 1];
            if ((prefix !== 0x48 && prefix !== 0x4c) || (bytes[index + 1] & 0xc7) !== 5) {
                continue;
            }

            // RIP-relative MOV or LEA addresses are based on the next instruction.
            const pc = address + index - 1;
            const target = pc + 7 + code.getInt32(index + 2, true);
            if (slots.has(target)) {
                yield { start: pc, end: pc + 7, target };
            }
        }
    }
}
