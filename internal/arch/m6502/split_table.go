package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
)

// followSplitJumpTable recognizes two indexed loads that write the pointer
// of an indirect jump. sourceEnd is the end of these stores. The distance
// between the arrays bounds the entry count.
func (ar *Arch6502) followSplitJumpTable(sourceEnd uint16, jump *offset.DisasmOffset, context []*offset.DisasmOffset,
	addresses []uint16) bool {

	if ar.followSteppedJumpTable(sourceEnd, jump, context, addresses) {
		return true
	}
	if len(context) < 4 || len(jump.Data) != 3 {
		return false
	}
	context = context[len(context)-4:]
	addresses = addresses[len(addresses)-4:]
	var code []byte
	for i, info := range context {
		code = append(code, info.Data...)
		next := sourceEnd
		if i+1 < len(addresses) {
			next = addresses[i+1]
		}

		if addresses[i]+uint16(len(info.Data)) != next {
			return false
		}
	}

	pointer := binary.LittleEndian.Uint16(jump.Data[1:])
	low, high, ok := pointerTableSources(code, pointer)
	if !ok || min(low, high) < ar.codeBaseAddress {
		return false
	}
	// The jump engine handles little-endian words.
	if low == high+1 {
		index := ar.callbackTableIndex(addresses[0], code[0], context[0].Context)
		if index.mask&1 == 0 || index.value&1 != 0 || !ar.isJumpTableRAMPointer(pointer) {
			return false
		}
		ar.followInterleavedTableEntries(low, high, index)

		return true
	}
	table, ok := splitTableRanges(low, high)
	if !ok {
		return false
	}
	ar.followSplitTableEntries(table)

	return true
}

func (ar *Arch6502) followSplitTableEntries(table splitJumpTable) {
	for i := range table.count {
		low := table.low + i
		high := table.high + i
		if int(max(table.low, table.high))+int(i) >= int(ar.LastCodeAddress()) ||
			!ar.isSplitTableByte(low) || !ar.isSplitTableByte(high) {

			return
		}
		lo, err := ar.dis.ReadMemory(low)
		if err != nil {
			return
		}
		hi, err := ar.dis.ReadMemory(high)
		if err != nil {
			return
		}
		target := uint16(lo) | uint16(hi)<<8
		if target < ar.codeBaseAddress || target >= ar.LastCodeAddress() || table.contains(target) {
			return
		}
		ar.dis.AddAddressToParse(target, target, low, nil, true)
	}
}

// isSplitTableByte permits a dispatcher to read bytes already decoded as
// instructions. This read does not change their classification. Explicit
// code hints and pointer records still stop inferred table entries.
func (ar *Arch6502) isSplitTableByte(address uint16) bool {
	info := ar.mapper.OffsetInfo(address)
	return info != nil && info.CodeHint != program.CodeOffset && !info.IsType(program.FunctionReference)
}

func (ar *Arch6502) isTableByte(address uint16) bool {
	info := ar.mapper.OffsetInfo(address)
	return info != nil && info.CodeHint != program.CodeOffset &&
		!info.IsType(program.CodeOffset|program.CodeAsData|program.FunctionReference)
}

// splitJumpTable stores the separate low-byte and high-byte arrays of targets.
type splitJumpTable struct {
	low, high uint16
	count     uint16
}

func (tb splitJumpTable) contains(address uint16) bool {
	return address >= tb.low && address-tb.low < tb.count || address >= tb.high && address-tb.high < tb.count
}

// splitTableSources requires the same indexed load in both pairs. Thus the
// first load cannot change the index of the second load. Stores must write
// the two pointer bytes that the 6502 reads, including its page wrap.
func splitTableSources(code []byte, pointer uint16) (splitJumpTable, bool) {
	low, high, ok := pointerTableSources(code, pointer)
	if !ok {
		return splitJumpTable{}, false
	}
	return splitTableRanges(low, high)
}

// pointerTableSources checks that two indexed loads supply the jump pointer.
func pointerTableSources(code []byte, pointer uint16) (uint16, uint16, bool) {
	low, high, step, ok := steppedPointerTableSources(code, pointer)
	return low, high, ok && step == 0
}

func splitTableRanges(low, high uint16) (splitJumpTable, bool) {
	count := max(low, high) - min(low, high)
	if count < 2 || count > 256 {
		return splitJumpTable{}, false
	}
	return splitJumpTable{
		low:   low,
		high:  high,
		count: count,
	}, true
}

// tableByteSource reads an indexed load and its matching direct store.
// The loaded register can be A, X, or Y; the index must be another register.
func tableByteSource(code []byte) (table, destination uint16, remaining []byte, ok bool) {
	if len(code) < 5 {
		return 0, 0, nil, false
	}
	var store byte
	switch code[0] {
	case 0xbd, 0xb9: // LDA absolute,X or absolute,Y.
		store = 0x85
	case 0xbe: // LDX absolute,Y.
		store = 0x86
	case 0xbc: // LDY absolute,X.
		store = 0x84
	default:
		return 0, 0, nil, false
	}

	size := 5
	destination = uint16(code[4])
	switch code[3] {
	case store:
	case store + 8:
		if len(code) < 6 {
			return 0, 0, nil, false
		}
		size = 6
		destination |= uint16(code[5]) << 8

	default:
		return 0, 0, nil, false
	}

	return binary.LittleEndian.Uint16(code[1:3]), destination, code[size:], true
}
