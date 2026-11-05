package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/offset"
)

// followSteppedJumpTable checks two pointer loads with one index step.
// The index before the first load must select complete words.
func (ar *Arch6502) followSteppedJumpTable(end uint16, jump *offset.DisasmOffset, context []*offset.DisasmOffset,
	addresses []uint16) bool {

	if len(context) < 5 || len(jump.Data) != 3 {
		return false
	}
	context = context[len(context)-5:]
	addresses = addresses[len(addresses)-5:]
	code, ok := contiguousCode(end, context, addresses)
	if !ok {
		return false
	}

	pointer := binary.LittleEndian.Uint16(jump.Data[1:])
	low, high, step, ok := steppedPointerTableSources(code, pointer)
	if !ok || step == 0 || min(low, high) < ar.codeBaseAddress {
		return false
	}
	if _, ramPointer := ar.jumpPointerRAM(pointer); !ramPointer {
		return false
	}
	index := ar.callbackTableIndex(addresses[0], code[0], context[0].Context)
	index = steppedTableIndex(index, step)
	if !wordAligned(index) {
		return false
	}
	ar.followInterleavedTableEntries(low, high, index)

	return true
}

func (ar *Arch6502) followInterleavedTableEntries(low, high uint16, index knownByte) {
	base := int(min(low, high))
	limit := min(base+256, int(ar.LastCodeAddress()))
	for i := uint16(0); int(max(low, high))+int(i) < limit; i += 2 {
		if !ar.isTableByte(low+i) || !ar.isTableByte(high+i) {
			return
		}
		target, valid := ar.readSplitTableEntry(low+i, high+i)
		if !valid {
			return
		}
		limit = interleavedTargetLimit(low, high, target, limit)
		if int(max(low, high))+int(i) >= limit {
			return
		}

		if byte(i)&index.mask == index.value {
			ar.dis.AddAddressToParse(target, target, low+i, nil, true)
		}
	}
}
