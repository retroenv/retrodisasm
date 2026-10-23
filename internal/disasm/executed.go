package disasm

import "github.com/retroenv/retrogolib/set"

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
// operand byte of an instruction that an emulator executed, but not an
// executed opcode. An executed branch does not prove that its target ran.
func (dis *Disasm) IsExecutedOperand(address uint16) bool {
	if dis.executed == nil {
		return false
	}
	physical, ok := dis.mapper.Resolve(address)
	return ok && dis.executed.operands.Contains(physical)
}

// executedCode holds the instructions that an emulator executed, by ROM
// offset. A byte can be both an operand and an opcode when code overlaps.
// The operands set excludes these executed opcodes.
type executedCode struct {
	opcodes  set.Set[int]
	operands set.Set[int] // operand bytes that are no executed opcode
}
