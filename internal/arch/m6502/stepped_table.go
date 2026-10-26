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
	var code []byte
	for i, info := range context {
		next := end
		if i+1 < len(addresses) {
			next = addresses[i+1]
		}

		if addresses[i]+uint16(len(info.Data)) != next {
			return false
		}
		code = append(code, info.Data...)
	}

	pointer := binary.LittleEndian.Uint16(jump.Data[1:])
	low, high, step, ok := steppedPointerTableSources(code, pointer)
	if !ok || step == 0 || min(low, high) < ar.codeBaseAddress {
		return false
	}
	if !ar.isJumpTableRAMPointer(pointer) {
		return false
	}
	index := ar.callbackTableIndex(addresses[0], code[0], context[0].Context)
	index = steppedTableIndex(index, step)
	if index.mask&1 == 0 {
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
		target, valid := ar.readCallbackTableEntry(low+i, high+i)
		if !valid {
			return
		}
		if int(target) >= base {
			limit = min(limit, int(target))
			if int(max(low, high))+int(i) >= limit {
				return
			}
		}

		if byte(i)&index.mask == index.value {
			ar.dis.AddAddressToParse(target, target, low+i, nil, true)
		}
	}
}

func (ar *Arch6502) isJumpTableRAMPointer(pointer uint16) bool {
	low, lowOK := ar.callbackRAMAddress(pointer)
	high, highOK := ar.callbackRAMAddress(pointer&0xff00 | uint16(byte(pointer+1)))

	return lowOK && highOK && low != high
}
