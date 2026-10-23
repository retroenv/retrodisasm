package disasm

import (
	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrogolib/set"
)

// IsExecutedOpcode reports whether an emulator executed an instruction at
// the address in the mapped bank.
func (dis *Disasm) IsExecutedOpcode(address uint16) bool {
	if dis.executed == nil {
		return false
	}
	physical, ok := dis.mapper.Resolve(address)
	return ok && dis.executed.opcodes.Contains(physical)
}

// IsExecutedOperand reports whether the address in the mapped bank is an
// operand byte of an instruction that an emulator executed.
func (dis *Disasm) IsExecutedOperand(address uint16) bool {
	if dis.executed == nil {
		return false
	}
	physical, ok := dis.mapper.Resolve(address)
	return ok && dis.executed.operands.Contains(physical)
}

// splitsExecutedInstruction reports whether an instruction start at the
// address splits an executed instruction. An operand byte of an executed
// instruction is no instruction start, unless an executed instruction
// branches to it.
func (dis *Disasm) splitsExecutedInstruction(address, from uint16, currentInstruction instruction.Instruction) bool {
	return dis.IsExecutedOperand(address) && (currentInstruction == nil || !dis.IsExecutedOpcode(from))
}

// executedCode holds the instructions that an emulator executed, by ROM
// offset. The executed instructions are code for certain, and code that
// overlaps them is wrong.
type executedCode struct {
	opcodes  set.Set[int]
	operands set.Set[int] // operand bytes that are no executed opcode
}
