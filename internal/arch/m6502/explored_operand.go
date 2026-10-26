package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

// IsExploredOperand checks whether an explored instruction owns this byte.
// The caller selects the strength of the instruction evidence. An owner in
// another mapped bank cannot establish an operand in this bank.
func (ar *Arch6502) IsExploredOperand(address uint16, isOpcode func(uint16) bool) bool {
	bank := ar.mapper.MappedBank(address)
	if bank == nil {
		return false
	}
	for distance := uint16(1); distance < cpu6502.MaxOpcodeSize && distance <= address; distance++ {
		start := address - distance
		if !isOpcode(start) {
			continue
		}
		owner := ar.mapper.MappedBank(start)
		if owner == nil || owner.ID() != bank.ID() {
			continue
		}
		value, err := ar.dis.ReadMemory(start)
		if err != nil {
			continue
		}
		op := cpu6502.Opcodes[value]
		if op.Instruction != nil && flowInstructionSize(op) > int(distance) {
			return true
		}
	}

	return false
}
