package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// plausibleMappedInstruction also permits data access to mapper control ports.
func plausibleMappedInstruction(mem *mapper.Mapper, ins flowInstruction) bool {
	if plausibleInstruction(ins) {
		return true
	}
	if isUnofficialInstruction(ins.op.Instruction) || ins.op.Instruction.Name == cpu6502.BrkName {
		return false
	}
	if ins.op.Instruction.Name == cpu6502.JsrName ||
		ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing != cpu6502.IndirectAddressing {

		return false
	}
	return mem.IsRegister(ins.operand)
}
