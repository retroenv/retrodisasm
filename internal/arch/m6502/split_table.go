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
	code, ok := contiguousCode(sourceEnd, context, addresses)
	if !ok {
		return false
	}

	pointer := binary.LittleEndian.Uint16(jump.Data[1:])
	low, high, ok := pointerTableSources(code, pointer)
	if !ok || min(low, high) < ar.codeBaseAddress {
		return false
	}
	// The jump engine handles little-endian words.
	if low == high+1 {
		index := ar.callbackTableIndex(addresses[0], code[0], context[0].Context)
		_, ramPointer := ar.jumpPointerRAM(pointer)
		if index.mask&1 == 0 || index.value&1 != 0 || !ramPointer {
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
		target, valid := ar.readSplitTableEntry(low, table.high+i)
		if !valid || table.contains(target) {
			return
		}
		ar.dis.AddAddressToParse(target, target, low, nil, true)
	}
}

// readSplitTableEntry reads the target word of one table entry. The target
// must be in the code address range.
func (ar *Arch6502) readSplitTableEntry(low, high uint16) (uint16, bool) {
	if max(low, high) >= ar.LastCodeAddress() || !ar.isSplitTableByte(low) || !ar.isSplitTableByte(high) {
		return 0, false
	}
	lo, lowErr := ar.dis.ReadMemory(low)
	hi, highErr := ar.dis.ReadMemory(high)
	target := uint16(lo) | uint16(hi)<<8

	return target, lowErr == nil && highErr == nil && target >= ar.codeBaseAddress && target < ar.LastCodeAddress()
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

// pointerTableSources requires the same indexed load in both pairs. Thus the
// first load cannot change the index of the second load. Stores must write
// the two pointer bytes that the 6502 reads, including its page wrap.
func pointerTableSources(code []byte, pointer uint16) (uint16, uint16, bool) {
	low, high, step, ok := steppedPointerTableSources(code, pointer)
	return low, high, ok && step == 0
}

// contiguousCode joins the bytes of context instructions that end at end.
// The instructions must follow each other without a gap.
func contiguousCode(end uint16, context []*offset.DisasmOffset, addresses []uint16) ([]byte, bool) {
	var code []byte
	for i, info := range context {
		next := end
		if i+1 < len(addresses) {
			next = addresses[i+1]
		}

		if addresses[i]+uint16(len(info.Data)) != next {
			return nil, false
		}
		code = append(code, info.Data...)
	}

	return code, true
}

// interleavedTargetLimit lowers the table limit to a target at or after the
// table start. Code at the target cannot be part of the table.
func interleavedTargetLimit(low, high, target uint16, limit int) int {
	if int(target) >= int(min(low, high)) {
		return min(limit, int(target))
	}
	return limit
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
	case opcodeLdaAbsoluteX, opcodeLdaAbsoluteY:
		store = opcodeStaZeroPage
	case opcodeLdxAbsoluteY:
		store = opcodeStxZeroPage
	case opcodeLdyAbsoluteX:
		store = opcodeStyZeroPage
	default:
		return 0, 0, nil, false
	}

	destination, size, ok := directStore(code, 3, store)
	if !ok {
		return 0, 0, nil, false
	}
	return binary.LittleEndian.Uint16(code[1:3]), destination, code[size:], true
}

// directStore reads a zero-page or absolute store at code[at]. The zero-page
// store opcode selects the register. The result is the store destination and
// the index after the store.
func directStore(code []byte, at int, zeroPageStore byte) (uint16, int, bool) {
	if len(code) < at+2 {
		return 0, 0, false
	}
	destination := uint16(code[at+1])
	switch code[at] {
	case zeroPageStore:
		return destination, at + 2, true

	case zeroPageStore + absoluteStoreOffset:
		if len(code) < at+3 {
			return 0, 0, false
		}
		return destination | uint16(code[at+2])<<8, at + 3, true

	default:
		return 0, 0, false
	}
}
