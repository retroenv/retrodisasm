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
	pointer := binary.LittleEndian.Uint16(jump.Data[1:])
	low, lowRAM := ar.callbackRAMAddress(pointer)
	high, highRAM := ar.callbackRAMAddress(pointer&0xff00 | uint16(byte(pointer+1)))
	if !lowRAM || !highRAM || low == high {
		return false
	}
	context, addresses := ar.preparedTableContext(address, jump.Context)
	for end := len(context) - 1; end >= 4; end-- {
		if !ar.tablePreparationKeepsPointer(context[end:], addresses[end:], address, [2]uint16{low, high}) {
			continue
		}
		if ar.followSplitJumpTable(addresses[end], jump, context[end-4:end], addresses[end-4:end]) {
			return true
		}
	}

	return false
}

func (ar *Arch6502) preparedTableContext(end, context uint16) ([]*offset.DisasmOffset, []uint16) {
	lower := max(ar.codeBaseAddress, context)
	if int(end)-int(lower) > jumpEngineMaxContextSize {
		lower = end - jumpEngineMaxContextSize
	}

	var instructions []*offset.DisasmOffset
	var addresses []uint16
	for end > lower {
		address, info := ar.previousCallInstruction(end, lower)
		if info == nil {
			break
		}
		if _, ok := decodeTableInstruction(info.Data); !ok {
			break
		}
		instructions = append(instructions, info)
		addresses = append(addresses, address)
		end = address
	}

	slices.Reverse(instructions)
	slices.Reverse(addresses)

	return instructions, addresses
}

func (ar *Arch6502) tablePreparationKeepsPointer(context []*offset.DisasmOffset, addresses []uint16, end uint16,
	pointer [2]uint16) bool {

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

func (ar *Arch6502) tablePreparationInstruction(ins flowInstruction, pointer [2]uint16) bool {
	if preservesStackedCall(ins.op) {
		return true
	}
	if !ins.writesRAM() ||
		(ins.op.Addressing != cpu6502.ZeroPageAddressing && ins.op.Addressing != cpu6502.AbsoluteAddressing) {

		return false
	}
	physical, writable := ar.callbackRAMAddress(ins.operand)

	return writable && physical != pointer[0] && physical != pointer[1]
}

func preparedTableTarget(ins flowInstruction, address uint16) (uint16, bool) {
	if ins.op.Addressing == cpu6502.RelativeAddressing {
		return address + 2 + uint16(int8(byte(ins.operand))), true
	}
	if ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing == cpu6502.AbsoluteAddressing {
		return ins.operand, true
	}
	return 0, false
}
