package mapper

import "github.com/retroenv/retrogolib/arch/system/nes/cartridge"

// nina001Register is the PRG latch of NINA-001. CHR registers do not change
// PRG. The RAM at all three register addresses remains accessible.
// https://www.nesdev.org/wiki/INES_Mapper_034
const nina001Register = 0x7ffd

func mapper34Layout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if err := checkPRGSize("mapper 34", size, minPRGSize, 0x800000); err != nil {
		return simpleModel{}, err
	}
	if err := checkSubmapper("mapper 34", cart, 2); err != nil {
		return simpleModel{}, err
	}
	layout := simpleModel{
		size:      size,
		mode:      switchWhole,
		bankMask:  0xff,
		conflicts: busConflictAND,
	}
	if nina001Board(cart) {
		layout.registerMask = 0xffff
		layout.registerBase = nina001Register
		layout.conflicts = busConflictNone
	}

	// Oversized BNROM connects more bank bits to the 32 KiB latch.
	// https://pubby.games/nesfab/doc.html#bnrom
	return layout, nil
}

func nina001Board(cart *cartridge.Cartridge) bool {
	if number := submapper(cart); number != 0 {
		return number == 1
	}
	return len(cart.CHR) > 0x2000
}
