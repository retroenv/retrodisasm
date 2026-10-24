package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

// nina001 maps the PRG latch at $7FFD. CHR registers do not change PRG.
// The RAM at all three register addresses remains accessible.
// https://www.nesdev.org/wiki/INES_Mapper_034
type nina001 struct {
	simpleModel
}

func (nm nina001) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if address != 0x7ffd {
		return state, false
	}
	return nm.simpleModel.Write(state, 0x8000, value)
}

func (nm nina001) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if address != 0x7ffd {
		return state, false
	}
	return nm.simpleModel.WritePartial(state, 0x8000, value, mask)
}

func mapper34Layout(cart *cartridge.Cartridge) (model, error) { //nolint:ireturn
	size := len(cart.PRG)
	if size < 0x8000 || size > 0x800000 || size&(size-1) != 0 {
		return nil, fmt.Errorf("invalid mapper 34 PRG size %d: expected a power of two from 32 to 8192 KiB", size)
	}
	if cart.NES2 != nil && cart.NES2.Submapper > 2 {
		return nil, fmt.Errorf("unsupported mapper 34 submapper %d", cart.NES2.Submapper)
	}
	base := simpleModel{
		size:      size,
		mode:      switchWhole,
		bankMask:  0xff,
		conflicts: busConflictAND,
	}
	if nina001Board(cart) {
		base.conflicts = busConflictNone
		return nina001{
			simpleModel: base,
		}, nil
	}
	// Oversized BNROM connects more bank bits to the 32 KiB latch.
	// https://pubby.games/nesfab/doc.html#bnrom
	return base, nil
}

func nina001Board(cart *cartridge.Cartridge) bool {
	if cart.NES2 != nil && cart.NES2.Submapper != 0 {
		return cart.NES2.Submapper == 1
	}
	return len(cart.CHR) > 0x2000
}
