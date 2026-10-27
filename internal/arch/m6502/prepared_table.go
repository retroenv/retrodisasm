package m6502

import (
	"encoding/binary"
	"slices"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// followPreparedSplitTable permits preparation after the two pointer stores.
// Every preparation path must keep the pointer and the ROM mapping unchanged.
func (ar *Arch6502) followPreparedSplitTable(address uint16, jump *offset.DisasmOffset) bool {
	if len(jump.Data) != 3 {
		return false
	}
	pointer, ok := ar.jumpPointerRAM(binary.LittleEndian.Uint16(jump.Data[1:]))
	if !ok {
		return false
	}
	context, addresses := ar.preparedTableContext(address, jump.Context)
	for end := len(context) - 1; end >= 4; end-- {
		if !ar.tablePreparationKeepsPointer(context[end:], addresses[end:], address, pointer) {
			continue
		}
		if ar.followSplitJumpTable(addresses[end], jump, context[end-4:end], addresses[end-4:end]) {
			return true
		}
	}

	return false
}

func (ar *Arch6502) preparedTableContext(end, context uint16) ([]*offset.DisasmOffset, []uint16) {
	return ar.previousInstructions(end, ar.backwardScanLimit(end, context), decodesTableInstruction)
}

func (ar *Arch6502) tablePreparationKeepsPointer(context []*offset.DisasmOffset, addresses []uint16, end uint16,
	pointer callbackPointer) bool {

	for i, info := range context {
		ins, ok := decodeTableInstruction(info.Data)
		if !ok {
			return false
		}
		if target, transfer := preparedTableTarget(ins, addresses[i]); transfer {
			if _, internal := slices.BinarySearch(addresses, target); !internal && target != end {
				return false
			}
			continue
		}
		if !ar.tablePreparationInstruction(ins, pointer) {
			return false
		}
	}

	return true
}

func (ar *Arch6502) tablePreparationInstruction(ins flowInstruction, pointer callbackPointer) bool {
	if preservesStackedCall(ins.op) {
		return true
	}
	if !ins.writesRAM() ||
		(ins.op.Addressing != cpu6502.ZeroPageAddressing && ins.op.Addressing != cpu6502.AbsoluteAddressing) {

		return false
	}
	physical, writable := ar.callbackRAMAddress(ins.operand)

	return writable && physical != pointer.low && physical != pointer.high
}

func preparedTableTarget(ins flowInstruction, address uint16) (uint16, bool) {
	if ins.op.Addressing == cpu6502.RelativeAddressing {
		return relativeBranchTarget(address, byte(ins.operand)), true
	}
	if ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing == cpu6502.AbsoluteAddressing {
		return ins.operand, true
	}
	return 0, false
}

// decodesTableInstruction accepts an instruction that a table preparation
// can contain.
func decodesTableInstruction(_ uint16, info *offset.DisasmOffset) bool {
	_, ok := decodeTableInstruction(info.Data)
	return ok
}
