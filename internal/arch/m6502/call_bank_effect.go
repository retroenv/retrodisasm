package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const (
	bankHelperMaxBytes = 48
	bankHelperMaxDepth = 3
)

// CallMaySelectOtherBank checks preceding stores and short linear helpers.
// A possible bank change makes an unexplored call target uncertain.
// The scan follows the fall-through path of a conditional branch.
func (ar *Arch6502) CallMaySelectOtherBank(from, target uint16) bool {
	mem, ok := ar.mapper.(*mapper.Mapper)
	source := ar.mapper.OffsetInfo(from)
	if !ok || source == nil {
		return false
	}
	context := source.Context
	for range 16 {
		if ar.dis.IsBranchDestination(from) {
			return false
		}
		start, info := ar.previousParsedInstruction(from)
		if info == nil || info.Context != context {
			return false
		}
		op := cpu6502.Opcodes[info.Data[0]]
		if op.Instruction == nil || op.Instruction.Unofficial {
			return false
		}
		if op.Instruction.Name == cpu6502.JsrName &&
			ar.helperMaySelectOtherBank(mem, binary.LittleEndian.Uint16(info.Data[1:]), target, 0) {

			return true
		}
		if cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(op.Instruction.Name) {
			return false
		}
		if stop, possible := ar.storeMaySelectOtherBank(mem, start, info, op, target); stop {
			return possible
		}
		from = start
	}

	return false
}

func (ar *Arch6502) helperMaySelectOtherBank(mem *mapper.Mapper, start, target uint16, depth int) bool {
	if depth >= bankHelperMaxDepth {
		return false
	}
	for size := 0; size < bankHelperMaxBytes; {
		ins, valid := readFlowInstruction(mem, mem.Snapshot(), start+uint16(size))
		if !valid || ins.op.Instruction.Unofficial {
			return false
		}
		if ins.op.Instruction.Name == cpu6502.JsrName &&
			ar.helperMaySelectOtherBank(mem, ins.operand, target, depth+1) {

			return true
		}
		if cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) ||
			ins.op.Addressing == cpu6502.RelativeAddressing {

			return false
		}
		if ins.writesRAM() && ins.op.Addressing == cpu6502.AbsoluteAddressing &&
			mem.WriteMaySelectOtherBank(ins.operand, 0, 0, target) {

			return true
		}
		size += ins.size
	}

	return false
}

func (ar *Arch6502) storeMaySelectOtherBank(mem *mapper.Mapper, start uint16, info *offset.DisasmOffset,
	op cpu6502.Opcode, target uint16) (bool, bool) {

	ins := flowInstruction{
		op: op,
	}
	if !ins.writesRAM() || op.Addressing != cpu6502.AbsoluteAddressing {
		return false, false
	}
	address := binary.LittleEndian.Uint16(info.Data[1:])
	if !mem.IsRegister(address) {
		return false, false
	}
	value, known := ar.mapperStoreLiteral(start, info)
	mask := byte(0)
	if known {
		mask = 0xff
	}

	return true, mem.WriteMaySelectOtherBank(address, value, mask, target)
}
