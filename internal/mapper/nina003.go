package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

type nina003 struct {
	simpleModel
}

// Write decodes the mirrored control port. Only bit 3 selects PRG ROM.
func (nn nina003) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if !HasExpansionRegister(79, address) {
		return state, false
	}

	return nn.simpleModel.Write(state, 0x8000, value)
}

func (nn nina003) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if !HasExpansionRegister(79, address) {
		return state, false
	}

	return nn.simpleModel.WritePartial(state, 0x8000, value, mask)
}

func nina003Layout(cart *cartridge.Cartridge) (nina003, error) {
	size := len(cart.PRG)
	if size != 0x8000 && size != 0x10000 {
		return nina003{}, fmt.Errorf("invalid NINA-003 PRG size %d: expected 32 or 64 KiB", size)
	}
	if cart.NES2 != nil && cart.NES2.Submapper != 0 {
		return nina003{}, fmt.Errorf("unsupported NINA-003 submapper %d", cart.NES2.Submapper)
	}

	return nina003{
		simpleModel: simpleModel{
			size:      size,
			mode:      switchWhole,
			bankMask:  1,
			bankShift: 3,
			conflicts: busConflictNone,
		},
	}, nil
}
