package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

func camericaLayout(cart *cartridge.Cartridge) (simpleModel, error) {
	mask := byte(0x0f)
	limit := 0x40000
	if cart.NES2 != nil {
		switch cart.NES2.Submapper {
		case 0:
		case 1:
			mask = 7
			limit = 0x20000

		default:
			return simpleModel{}, fmt.Errorf("unsupported Camerica submapper %d", cart.NES2.Submapper)
		}
	}

	size := len(cart.PRG)
	if size < 0x8000 || size > limit || size&(size-1) != 0 {
		return simpleModel{}, fmt.Errorf("invalid Camerica PRG size %d: expected a power of two from 32 to %d KiB",
			size, limit/1024)
	}

	return simpleModel{
		size:          size,
		mode:          switchLower,
		bankMask:      mask,
		registerStart: 0xc000,
		conflicts:     busConflictNone,
	}, nil
}
