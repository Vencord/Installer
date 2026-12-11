function* packedRelativeRelocations(data: DataView, relativeType: number, budget: { remaining: number }) {
    if (data.byteLength < 4 || data.getUint32(0) !== 0x41505332) {
        throw new Error("Invalid Android packed ELF relocations.");
    }

    let cursor = 4;
    function readSignedLeb128() {
        let value = 0;
        for (let shift = 0; shift <= 49 && cursor < data.byteLength; shift += 7) {
            const byte = data.getUint8(cursor++);
            const payload = byte & 0x7f;
            if ((byte & 0x80) === 0) {
                const signed = payload >= 0x40 ? payload - 0x80 : payload;
                value += signed * 2 ** shift;
                if (Number.isSafeInteger(value)) {
                    return value;
                }
                break;
            }
            value += payload * 2 ** shift;
        }
        throw new Error("Invalid signed LEB128 in Android packed ELF relocations.");
    }

    let remaining = readSignedLeb128();
    let address = readSignedLeb128();
    let addend = 0;
    if (remaining < 0 || address < 0) {
        throw new Error("Invalid Android packed ELF relocation header.");
    }
    if (remaining > budget.remaining) {
        throw new Error("Android packed ELF relocations exceed the expansion limit.");
    }
    budget.remaining -= remaining;

    while (remaining > 0) {
        const count = readSignedLeb128();
        const flags = readSignedLeb128();
        const hasAddend = (flags & 8) !== 0;
        const groupedAddend = (flags & 4) !== 0;
        if (count <= 0 || count > remaining || flags < 0 || flags > 15 || (groupedAddend && !hasAddend)) {
            throw new Error("Invalid Android packed ELF relocation group.");
        }
        remaining -= count;

        const offsetDelta = flags & 2 ? readSignedLeb128() : undefined;
        const info = flags & 1 ? readSignedLeb128() : undefined;
        if (groupedAddend) {
            addend += readSignedLeb128();
        } else if (!hasAddend) {
            addend = 0;
        }

        for (let index = 0; index < count; index++) {
            address += offsetDelta ?? readSignedLeb128();
            const relocationInfo = info ?? readSignedLeb128();
            if (hasAddend && !groupedAddend) {
                addend += readSignedLeb128();
            }
            if (!Number.isSafeInteger(address) || address < 0 || !Number.isSafeInteger(addend)) {
                throw new Error("Invalid Android packed ELF relocation value.");
            }
            if (relocationInfo === relativeType) {
                yield { address, addend };
            }
        }
    }
}

function* plainRelativeRelocations(data: DataView, relativeInfo: bigint) {
    if (data.byteLength % 24 !== 0) {
        throw new Error("Invalid ELF64 RELA section size.");
    }
    for (let offset = 0; offset < data.byteLength; offset += 24) {
        if (data.getBigUint64(offset + 8, true) === relativeInfo) {
            yield {
                address: Number(data.getBigUint64(offset, true)),
                addend: Number(data.getBigInt64(offset + 16, true))
            };
        }
    }
}

export function* relativeRelocations(
    sections: { data: DataView; packed: boolean }[],
    relativeType: number,
    expansionLimit: number
) {
    const budget = { remaining: expansionLimit };
    const relativeInfo = BigInt(relativeType);
    for (const { data, packed } of sections) {
        if (packed) {
            yield* packedRelativeRelocations(data, relativeType, budget);
        } else {
            yield* plainRelativeRelocations(data, relativeInfo);
        }
    }
}
