package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// recordCallbackTableAssignment checks two complete indexed-load/store pairs.
// Their stored pointer can be used by another code context in this bank view.
func (ar *Arch6502) recordCallbackTableAssignment(address uint16, store *offset.DisasmOffset) {
	for _, size := range []int{2, 3} {
		start, code, ok := ar.precedingInstructions(address, store.Context, []int{3, size, 3},
			sequenceSameContext|sequenceNoCodeAsData)
		if !ok {
			continue
		}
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
		ar.scanCallbackTable(pointer.reversed(), second, first, index, address)
	}
}

func (ar *Arch6502) callbackTablePointer(first, second uint16) (callbackPointer, bool) {
	pointer, ok := ar.callbackRAMPointer(first, second)
	return pointer, ok && !isStackRAM(pointer.low) && !isStackRAM(pointer.high)
}

// callbackTableIndex uses decoded straight-line preparation to bound an index.
// A branch destination can bypass earlier instructions and ends the scan.
// A conditional branch does not change the registers when it continues at
// the next instruction, so the scan continues before it.
func (ar *Arch6502) callbackTableIndex(address uint16, opcode byte, context uint16) knownByte {
	prefix, _ := ar.previousInstructions(address, ar.backwardScanLimit(address, context),
		func(end uint16, info *offset.DisasmOffset) bool {
			return !ar.dis.IsBranchDestination(end) && info.Context == context &&
				(localTableSource(info) || conditionalBranch(info))
		})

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

	return tableLoadIndex(regs, opcode)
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
	limit := int(ar.LastCodeAddress())
	for i := start; i < table.count && int(max(low, high))+int(i) < limit; i += step {
		target, valid := ar.readSplitTableEntry(low+i, high+i)
		if !valid {
			return
		}
		if step == 1 && table.contains(target) {
			return
		}

		if step == 2 {
			limit = interleavedTargetLimit(low, high, target, limit)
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
	if target, valid := ar.readSplitTableEntry(low+uint16(index), high+uint16(index)); valid {
		ar.addCallbackStore(pointer, target, from)
	}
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
