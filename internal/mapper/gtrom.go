package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

const (
	gtromControlMask = 0xd000
	gtromControlBase = 0x5000
)

type gtrom struct {
	simpleModel
}

// ReadBankLatch makes the bank unknown when a read can reach the control
// latch. The latch receives open bus, which this model does not track.
func (gt gtrom) ReadBankLatch(state Snapshot, address, mask uint16) (Snapshot, bool) {
	if address&mask&gtromControlMask != gtromControlBase&mask&gtromControlMask {
		return state, false
	}

	return gt.WritePartial(state, gtromControlBase, 0, 0)
}

// gtromLayout follows the control latch described in the GTROM board reference.
// The latch decodes both control ranges. Only bits 0-3 select PRG ROM.
// https://www.nesdev.org/wiki/GTROM
func gtromLayout(cart *cartridge.Cartridge) (gtrom, error) {
	size := len(cart.PRG)
	if err := checkPRGSize("GTROM", size, minPRGSize, 0x80000); err != nil {
		return gtrom{}, err
	}
	if len(cart.CHR) != 0 {
		return gtrom{}, fmt.Errorf("invalid GTROM CHR size %d: expected CHR RAM", len(cart.CHR))
	}
	if err := checkSubmapper("GTROM", cart, 0); err != nil {
		return gtrom{}, err
	}

	return gtrom{
		simpleModel: simpleModel{
			size:         size,
			mode:         switchWhole,
			bankMask:     15,
			registerMask: gtromControlMask,
			registerBase: gtromControlBase,
			conflicts:    busConflictNone,
		},
	}, nil
}
