package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

// unrom512Layout models the PRG latch. Flash commands do not change the
// input ROM used for static analysis.
func unrom512Layout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if size < 0x8000 || size > 0x80000 || size&(size-1) != 0 {
		return simpleModel{}, fmt.Errorf("invalid UNROM-512 PRG size %d: expected a power of two from 32 to 512 KiB", size)
	}
	var submapper byte
	if cart.NES2 != nil {
		submapper = cart.NES2.Submapper
	}

	if submapper > 4 || submapper == 2 && cart.Battery != 0 {
		return simpleModel{}, fmt.Errorf("unsupported UNROM-512 board: submapper %d, battery %d", submapper, cart.Battery)
	}
	start := uint16(0x8000)
	conflicts := busConflictAND
	if cart.Battery != 0 || submapper == 1 || submapper == 3 || submapper == 4 {
		start = 0xc000
		conflicts = busConflictNone
	}

	return simpleModel{
		size:          size,
		mode:          switchLower,
		bankMask:      0x1f,
		registerStart: start,
		conflicts:     conflicts,
	}, nil
}
