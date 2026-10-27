package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

// NINA-003 and NINA-006 decode the control port at each address from $4100
// to $5FFF that has address bit 8 set.
const (
	nina003ControlMask = 0xe100
	nina003ControlBase = 0x4100
)

// nina003Layout models the mirrored control port. Only bit 3 selects PRG ROM.
func nina003Layout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if size != 0x8000 && size != 0x10000 {
		return simpleModel{}, fmt.Errorf("invalid NINA-003 PRG size %d: expected 32 or 64 KiB", size)
	}
	if err := checkSubmapper("NINA-003", cart, 0); err != nil {
		return simpleModel{}, err
	}

	return simpleModel{
		size:         size,
		mode:         switchWhole,
		bankMask:     1,
		bankShift:    3,
		registerMask: nina003ControlMask,
		registerBase: nina003ControlBase,
		conflicts:    busConflictNone,
	}, nil
}
