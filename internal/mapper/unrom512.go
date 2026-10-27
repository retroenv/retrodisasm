package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

// unrom512Layout models the PRG latch. Flash commands do not change the
// input ROM used for static analysis.
func unrom512Layout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if err := checkPRGSize("UNROM-512", size, minPRGSize, 0x80000); err != nil {
		return simpleModel{}, err
	}
	number := submapper(cart)
	if number > 4 || number == 2 && cart.Battery != 0 {
		return simpleModel{}, fmt.Errorf("unsupported UNROM-512 board: submapper %d, battery %d", number, cart.Battery)
	}

	register := uint16(prgStartAddress)
	conflicts := busConflictAND
	if cart.Battery != 0 || number == 1 || number == 3 || number == 4 {
		register = upperRegister
		conflicts = busConflictNone
	}

	return simpleModel{
		size:         size,
		mode:         switchLower,
		bankMask:     0x1f,
		registerMask: register,
		registerBase: register,
		conflicts:    conflicts,
	}, nil
}
