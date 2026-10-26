package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// recordCallbackTableAssignment checks two complete indexed-load/store pairs.
// Their stored pointer can be used by another code context in this bank view.
func (ar *Arch6502) recordCallbackTableAssignment(address uint16, store *offset.DisasmOffset) {
	for _, size := range []int{2, 3} {
		prefix := 6 + size
		if int(address) < int(max(ar.codeBaseAddress, store.Context))+prefix {
			continue
		}
		start := address - uint16(prefix)
		code := ar.callbackTableBytes(start, size, store.Context)
		code = append(code, store.Data...)
		first, dest1, rest, ok := tableByteSource(code)
		if !ok || len(rest) == 0 {
			continue
		}
		second, dest2, rest, ok := tableByteSource(rest)
		if !ok || len(rest) != 0 || cpu6502.Opcodes[code[0]].Addressing != cpu6502.Opcodes[code[3+size]].Addressing {
			continue
		}
		pointer, valid := ar.callbackTablePointer(dest1, dest2)
		if !valid {
			continue
		}
		index := ar.callbackTableIndex(start, code[0], store.Context)
		ar.scanCallbackTable(pointer, first, second, index, address)
		pointer.low, pointer.high = pointer.high, pointer.low
		ar.scanCallbackTable(pointer, second, first, index, address)
	}
}

func (ar *Arch6502) callbackTablePointer(first, second uint16) (callbackPointer, bool) {
	low, lowOK := ar.callbackRAMAddress(first)
	high, highOK := ar.callbackRAMAddress(second)
	pointer := callbackPointer{
		low:  low,
		high: high,
	}

	return pointer, lowOK && highOK && low != high && !callbackTableStackByte(low) && !callbackTableStackByte(high)
}

func (ar *Arch6502) callbackTableBytes(address uint16, storeSize int, context uint16) []byte {
	var code []byte
	for _, size := range []int{3, storeSize, 3} {
		info := ar.mapper.OffsetInfo(address)
		if info == nil || info.Opcode == nil || len(info.Data) != size ||
			info.Context != context || info.IsType(program.CodeAsData) {

			return nil
		}
		code = append(code, info.Data...)
		address += uint16(size)
	}

	return code
}

// callbackTableIndex uses decoded straight-line preparation to bound an index.
// A branch destination can bypass earlier instructions and ends the scan.
func (ar *Arch6502) callbackTableIndex(address uint16, opcode byte, context uint16) knownByte {
	lower := max(ar.codeBaseAddress, context)
	if int(address)-int(lower) > jumpEngineMaxContextSize {
		lower = address - jumpEngineMaxContextSize
	}

	var prefix []*offset.DisasmOffset
	for address > lower && !ar.dis.IsBranchDestination(address) {
		start, info := ar.previousCallInstruction(address, lower)
		if info == nil || info.Context != context || !localTableSource(info) {
			break
		}
		prefix = append(prefix, info)
		address = start
	}

	slices.Reverse(prefix)
	regs := registers{}
	for _, info := range prefix {
		ins := flowInstruction{
			op:   cpu6502.Opcodes[info.Data[0]],
			size: len(info.Data),
		}
		if len(info.Data) > 1 {
			ins.operand = uint16(info.Data[1])
		}

		if len(info.Data) > 2 {
			ins.operand |= uint16(info.Data[2]) << 8
		}

		regs = ins.apply(nil, mapper.Snapshot{}, regs)
	}

	if cpu6502.Opcodes[opcode].Addressing == cpu6502.AbsoluteXAddressing {
		return regs.x
	}

	return regs.y
}

func (ar *Arch6502) scanCallbackTable(pointer callbackPointer, low, high uint16, index knownByte, from uint16) {
	if min(low, high) < ar.codeBaseAddress {
		return
	}
	if index.known() {
		ar.callbackTableEntry(pointer, low, high, index.value, from)
		return
	}
	table, start, step, valid := callbackTableRange(low, high, index)
	if !valid {
		return
	}
	base := int(min(low, high))
	limit := int(ar.LastCodeAddress())
	for i := start; i < table.count && int(max(low, high))+int(i) < limit; i += step {
		target, valid := ar.readCallbackTableEntry(low+i, high+i)
		if !valid {
			return
		}
		if step == 1 && table.contains(target) {
			return
		}

		if step == 2 && int(target) >= base {
			limit = min(limit, int(target))
			if int(max(low, high))+int(i) >= limit {
				return
			}
		}

		if byte(i)&index.mask == index.value {
			ar.addCallbackStore(pointer, target, from)
		}
	}
}

func (ar *Arch6502) callbackTableEntry(pointer callbackPointer, low, high uint16, index byte, from uint16) {
	if int(max(low, high))+int(index) >= int(ar.LastCodeAddress()) {
		return
	}
	if target, valid := ar.readCallbackTableEntry(low+uint16(index), high+uint16(index)); valid {
		ar.addCallbackStore(pointer, target, from)
	}
}

func (ar *Arch6502) readCallbackTableEntry(low, high uint16) (uint16, bool) {
	if max(low, high) >= ar.LastCodeAddress() || !ar.isSplitTableByte(low) || !ar.isSplitTableByte(high) {
		return 0, false
	}
	lo, lowErr := ar.dis.ReadMemory(low)
	hi, highErr := ar.dis.ReadMemory(high)
	target := uint16(lo) | uint16(hi)<<8

	return target, lowErr == nil && highErr == nil && target >= ar.codeBaseAddress && target < ar.LastCodeAddress()
}

func callbackTableRange(low, high uint16, index knownByte) (splitJumpTable, uint16, uint16, bool) {
	table, valid := splitTableRanges(low, high)
	if valid {
		return table, 0, 1, true
	}
	if max(low, high)-min(low, high) != 1 || index.mask&1 == 0 {
		return table, 0, 0, false
	}
	table = splitJumpTable{
		low:   low,
		high:  high,
		count: 256,
	}

	return table, uint16(index.value & 1), 2, true
}

func callbackTableStackByte(address uint16) bool {
	return address >= 0x100 && address < 0x200
}
