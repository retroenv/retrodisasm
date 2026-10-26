package mapper

import "cmp"

// InstructionLocation identifies an opcode by its physical PRG offset and CPU address.
type InstructionLocation struct {
	ROMOffset int
	Address   uint16
}

// Compare orders locations by physical PRG offset, then CPU address.
func (loc InstructionLocation) Compare(other InstructionLocation) int {
	return cmp.Or(cmp.Compare(loc.ROMOffset, other.ROMOffset), cmp.Compare(loc.Address, other.Address))
}
