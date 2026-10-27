package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

// minPRGSize is the smallest PRG size of the boards that switch 32 KiB or
// two 16 KiB windows.
const minPRGSize = 0x8000

type busConflict uint8

const (
	busConflictUnknown busConflict = iota
	busConflictNone
	busConflictAND
)

type window struct {
	address   uint16
	size      int
	romOffset int
}

// windowSet holds at most four PRG windows. Unused entries have size zero.
// A value avoids heap allocation for each ROM read.
type windowSet [4]window

// model separates hardware register behavior from storage and trace scheduling.
// Seeds are representative static mappings, not hardware power-on guarantees.
// Windows returns the windows that known registers select and unused entries.
// BankRegisters returns the registers that only select windows.
// InheritRegisters returns the registers that a called function can inherit
// from its caller: the bank numbers and the latches that only change the
// effect of later register writes. Registers that select a mode are not
// inherited, because programs keep them constant. WriteReads returns the
// registers that supply latch or ROM values for a write. The mask gives the
// known bits of the written CPU value.
// ReadRegisters returns the registers that can select the read address.
type model interface {
	BankRegisters() uint8
	InheritRegisters() uint8
	WriteReads(address uint16, value, mask byte) uint8
	BankSize() int
	BusConflicts() busConflict
	Origin(bank int) uint16
	PowerOn() Snapshot
	ReadRegisters(Snapshot, uint16) uint8
	Resolve(Snapshot, uint16) []Snapshot
	Seed(index int) Snapshot
	SeedCount() int
	Windows(Snapshot) windowSet
	Write(Snapshot, uint16, byte) (Snapshot, bool)
	WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool)
}

func nesLayout(cart *cartridge.Cartridge) (model, error) { //nolint:ireturn
	size := len(cart.PRG)
	switch cart.Mapper {
	case 0, 3:
		return fixedLayout(cart)

	case 2:
		return unromLayout(size)

	case 7:
		return axromLayout(size)

	case 11, 30, 34, 66, 71, 79, 111, 180, 232:
		return latchLayout(cart)

	case 1, 4, 9, 10:
		return mmcLayout(cart)
	default:
		return nil, fmt.Errorf("unsupported NES mapper %d: no PRG mapping model", cart.Mapper)
	}
}

func latchLayout(cart *cartridge.Cartridge) (model, error) { //nolint:ireturn
	switch cart.Mapper {
	case 11:
		return colorDreamsLayout(cart)
	case 30:
		return unrom512Layout(cart)
	case 34:
		return mapper34Layout(cart)
	case 66:
		return gxromLayout(len(cart.PRG))
	case 71:
		return camericaLayout(cart)
	case 79:
		return nina003Layout(cart)
	case 111:
		return gtromLayout(cart)
	case 180:
		return invertedUNROMLayout(cart)
	case 232:
		return quattroLayout(cart)

	default:
		return nil, fmt.Errorf("unsupported NES mapper %d: no PRG mapping model", cart.Mapper)
	}
}

func axromLayout(size int) (simpleModel, error) {
	if size == 0 || size%0x8000 != 0 {
		return simpleModel{}, fmt.Errorf("invalid AxROM PRG size %d: expected complete 32 KiB banks", size)
	}
	return simpleModel{
		size:     size,
		mode:     switchWhole,
		bankMask: 7,
	}, nil
}

func unromLayout(size int) (simpleModel, error) {
	if size < 0x8000 || size%0x4000 != 0 {
		return simpleModel{}, fmt.Errorf("invalid UNROM PRG size %d: expected at least two complete 16 KiB banks", size)
	}
	return simpleModel{
		size: size,
		mode: switchLower,
	}, nil
}

func invertedUNROMLayout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if err := checkPRGSize("inverted UNROM", size, minPRGSize, 0x20000); err != nil {
		return simpleModel{}, err
	}
	if err := checkSubmapper("inverted UNROM", cart, 0); err != nil {
		return simpleModel{}, err
	}

	return simpleModel{
		size:      size,
		mode:      switchUpper,
		bankMask:  7,
		conflicts: busConflictAND,
	}, nil
}

func fixedLayout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if size != 0x4000 && size != 0x8000 {
		return simpleModel{}, fmt.Errorf("invalid PRG size %d for mapper %d: expected 16 or 32 KiB", size, cart.Mapper)
	}
	return simpleModel{
		size: size,
		mode: fixed,
	}, nil
}

func colorDreamsLayout(cart *cartridge.Cartridge) (simpleModel, error) {
	size := len(cart.PRG)
	if err := checkPRGSize("Color Dreams", size, minPRGSize, 0x20000); err != nil {
		return simpleModel{}, err
	}
	if err := checkSubmapper("Color Dreams", cart, 2); err != nil {
		return simpleModel{}, err
	}

	conflicts := busConflictUnknown
	switch submapper(cart) {
	case 1:
		conflicts = busConflictNone
	case 2:
		conflicts = busConflictAND
	}

	return simpleModel{
		size:      size,
		mode:      switchWhole,
		bankMask:  3,
		conflicts: conflicts,
	}, nil
}

func gxromLayout(size int) (simpleModel, error) {
	if err := checkPRGSize("GxROM", size, minPRGSize, 0x20000); err != nil {
		return simpleModel{}, err
	}
	return simpleModel{
		size:      size,
		mode:      switchWhole,
		bankMask:  3,
		bankShift: 4,
	}, nil
}

func mmcLayout(cart *cartridge.Cartridge) (model, error) { //nolint:ireturn
	size := len(cart.PRG)
	limit := 0x40000
	switch cart.Mapper {
	case 4:
		limit = 0x80000
	case 9:
		limit = 0x20000
	}

	if size < 0x8000 || size > limit || size&(size-1) != 0 {
		return nil, fmt.Errorf("invalid PRG size %d for mapper %d: expected a power of two from 32 to %d KiB", size, cart.Mapper, limit/1024)
	}
	if cart.Mapper == 1 {
		return mmc1{
			size:  size,
			snrom: len(cart.CHR) <= 0x2000,
		}, nil
	}
	if cart.Mapper == 9 || cart.Mapper == 10 {
		bankSize := 0x2000
		if cart.Mapper == 10 {
			bankSize = 0x4000
		}

		return mmc2{
			size:     size,
			bankSize: bankSize,
		}, nil
	}
	return mmc3{size: size}, nil
}

// checkPRGSize returns an error if the PRG size is not a power of two in the
// range that the board supports.
func checkPRGSize(board string, size, minimum, maximum int) error {
	if size < minimum || size > maximum || size&(size-1) != 0 {
		return fmt.Errorf("invalid %s PRG size %d: expected a power of two from %d to %d KiB",
			board, size, minimum/1024, maximum/1024)
	}
	return nil
}

// checkSubmapper returns an error if the NES 2.0 submapper is higher than the
// highest submapper that the board model supports.
func checkSubmapper(board string, cart *cartridge.Cartridge, highest byte) error {
	if number := submapper(cart); number > highest {
		return fmt.Errorf("unsupported %s submapper %d", board, number)
	}
	return nil
}

// submapper returns the NES 2.0 submapper. An iNES header has submapper 0.
func submapper(cart *cartridge.Cartridge) byte {
	if cart.NES2 == nil {
		return 0
	}
	return cart.NES2.Submapper
}
