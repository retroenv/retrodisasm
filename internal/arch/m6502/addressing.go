package m6502

import (
	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// AddressingParam returns the address of the param if it references an address.
func (ar *Arch6502) AddressingParam(param any) (uint16, bool) {
	return cpu6502.OperandAddress(param)
}

// IsAddressingIndexed returns if the opcode is using indexed addressing.
func (ar *Arch6502) IsAddressingIndexed(opcode instruction.Opcode) bool {
	return cpu6502.AddressingMode(opcode.Addressing()).Indexed()
}
