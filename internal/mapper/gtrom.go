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

	return gt.simpleModel.WritePartial(state, 0x8000, 0, 0)
}

// Write decodes both control ranges. Only bits 0-3 select PRG ROM.
func (gt gtrom) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if !gtromRegister(address) {
		return state, false
	}

	return gt.simpleModel.Write(state, 0x8000, value)
}

func (gt gtrom) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if !gtromRegister(address) {
		return state, false
	}

	return gt.simpleModel.WritePartial(state, 0x8000, value, mask)
}

// gtromLayout follows the control latch described in the GTROM board reference.
// https://www.nesdev.org/wiki/GTROM
func gtromLayout(cart *cartridge.Cartridge) (gtrom, error) {
	size := len(cart.PRG)
	if size < 0x8000 || size > 0x80000 || size&(size-1) != 0 {
		return gtrom{}, fmt.Errorf("invalid GTROM PRG size %d: expected a power of two from 32 to 512 KiB", size)
	}
	if len(cart.CHR) != 0 {
		return gtrom{}, fmt.Errorf("invalid GTROM CHR size %d: expected CHR RAM", len(cart.CHR))
	}
	if cart.NES2 != nil && cart.NES2.Submapper != 0 {
		return gtrom{}, fmt.Errorf("unsupported GTROM submapper %d", cart.NES2.Submapper)
	}

	return gtrom{
		simpleModel: simpleModel{
			size:      size,
			mode:      switchWhole,
			bankMask:  15,
			conflicts: busConflictNone,
		},
	}, nil
}

func gtromRegister(address uint16) bool {
	return address&gtromControlMask == gtromControlBase
}
