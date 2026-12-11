import type { MappedSection } from "../../native/image.ts";
import { type Bytes, view } from "../../shared/binary.ts";

function matches(bytes: Bytes, offset: number, ...expected: number[]) {
    return expected.every((byte, index) => bytes[offset + index] === byte);
}

export function readX64JumpTable({ address, bytes }: MappedSection, offset: number) {
    if (offset > bytes.length - 16 || (bytes[offset] & 0xfb) !== 0x48 || !matches(bytes, offset + 1, 0x8d)) {
        return;
    }

    // LEA table, [RIP + disp32]; MOVSXD target, [table + index * 4]; ADD target, table; JMP target
    const lea = bytes[offset + 2];
    const table = ((bytes[offset] & 4) << 1) | ((lea >> 3) & 7);
    const [rex, , operand, sib] = bytes.subarray(offset + 7, offset + 11);
    const target = ((rex & 4) << 1) | ((operand >> 3) & 7);
    const index = ((rex & 2) << 2) | ((sib >> 3) & 7);
    const moveRex = 0x48 | ((target >> 3) << 2) | ((index >> 3) << 1) | (table >> 3);
    const moveOperand = 4 | ((target & 7) << 3);
    const moveSib = 0x80 | ((index & 7) << 3) | (table & 7);
    if (
        (lea & 0xc7) !== 5 ||
        !matches(bytes, offset + 7, moveRex, 0x63, moveOperand, moveSib) ||
        (table & 7) === 5 ||
        table === 4 ||
        index === 4 ||
        target === 4 ||
        table === index ||
        target === table
    ) {
        return;
    }

    const add = offset + 11;
    const opcode = bytes[add + 1];
    const [reg, rm] = opcode === 0x01 ? [table, target] : [target, table];
    const addRex = 0x48 | ((reg >> 3) << 2) | (rm >> 3);
    const addOperand = 0xc0 | ((reg & 7) << 3) | (rm & 7);
    const jump = target < 8 ? [0xff, 0xe0 | target] : [0x41, 0xff, 0xe0 | (target & 7)];
    if ((opcode !== 0x01 && opcode !== 0x03) || !matches(bytes, add, addRex, opcode, addOperand, ...jump)) {
        return;
    }

    const tableAddress = address + offset + 7 + view(bytes).getInt32(offset + 3, true);
    return {
        address: tableAddress,
        branchBase: tableAddress,
        entrySize: 4,
        scale: 1,
        end: add + 3 + jump.length,
        index,
        table,
        target
    };
}

export function readX64VisibilityDispatch(code: MappedSection, offset: number) {
    const table = readX64JumpTable(code, offset);
    if (!table || [table.index, table.table, table.target].includes(0)) {
        return;
    }

    // MOV AL, 1; LEA index, [panel - first]; CMP index, limit; JA default
    const { bytes } = code;
    const compare = offset - 5;
    const index = table.index & 7;
    const extendedIndex = Number(table.index >= 8);
    const lea = compare - 3 - extendedIndex * 2;
    const start = lea - 2;
    const operand = bytes[lea + extendedIndex + 1];
    const displacement = bytes[lea + extendedIndex + 2];
    const firstPanel = -((displacement << 24) >> 24);
    const limit = bytes[compare + 2];
    if (
        start < 0 ||
        !matches(bytes, start, 0xb0, 0x01) ||
        (extendedIndex && (bytes[lea] !== 0x44 || bytes[compare - 1] !== 0x41)) ||
        !matches(bytes, lea + extendedIndex, 0x8d) ||
        (operand & 0xf8) !== (0x40 | (index << 3)) ||
        (operand & 7) === 4 ||
        firstPanel < 0 ||
        limit > 0x7f ||
        !matches(bytes, compare, 0x83, 0xf8 | index, limit, 0x77)
    ) {
        return;
    }

    return {
        ...table,
        start,
        firstPanel,
        count: limit + 1,
        visibleTarget: (range: { start: number }) => (target: number) => x64ReturnsTrue(code, target, range.start)
    };
}

function x64ReturnsTrue(code: MappedSection, target: number, functionStart: number) {
    const { address, bytes } = code;
    const offset = target - address;
    return (
        bytes[offset] === 0xc3 ||
        (matches(bytes, functionStart - address, 0x55, 0x48, 0x89, 0xe5) && matches(bytes, offset, 0x5d, 0xc3))
    );
}
