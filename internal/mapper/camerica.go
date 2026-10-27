package mapper

import "github.com/retroenv/retrogolib/arch/system/nes/cartridge"

func camericaLayout(cart *cartridge.Cartridge) (simpleModel, error) {
	if err := checkSubmapper("Camerica", cart, 1); err != nil {
		return simpleModel{}, err
	}
	mask := byte(0x0f)
	limit := 0x40000
	if submapper(cart) == 1 {
		mask = 7
		limit = 0x20000
	}

	size := len(cart.PRG)
	if err := checkPRGSize("Camerica", size, minPRGSize, limit); err != nil {
		return simpleModel{}, err
	}

	return simpleModel{
		size:         size,
		mode:         switchLower,
		bankMask:     mask,
		registerMask: upperRegister,
		registerBase: upperRegister,
		conflicts:    busConflictNone,
	}, nil
}
