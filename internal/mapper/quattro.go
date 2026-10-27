package mapper

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

const (
	quattroBlock = iota
	quattroPage

	quattroBankSize  = 0x4000
	quattroBlockSize = 0x10000
)

// quattro models the two PRG latches of mapper 232. The upper window uses
// page 3 of the selected block. Submapper 1 exchanges the block-select bits.
// https://www.nesdev.org/wiki/INES_Mapper_232
// https://www.nesdev.org/wiki/NES_2.0_submappers#232:_Quattro
type quattro struct {
	size    int
	aladdin bool
}

func (qm quattro) BankRegisters() uint8 {
	if qm.size == quattroBlockSize {
		return 1 << quattroPage
	}
	return 1<<quattroBlock | 1<<quattroPage
}

func (qm quattro) InheritRegisters() uint8 { return qm.BankRegisters() }

func (qm quattro) ReadRegisters(_ Snapshot, address uint16) uint8 {
	if address < 0x8000 {
		return 0
	}
	if address >= 0xc000 {
		return qm.BankRegisters() & (1 << quattroBlock)
	}
	return qm.BankRegisters()
}

func (qm quattro) WriteReads(uint16, byte, byte) uint8 { return 0 }

func (qm quattro) BankSize() int { return quattroBankSize }

func (qm quattro) BusConflicts() busConflict { return busConflictNone }

func (qm quattro) Origin(bank int) uint16 {
	if bank&3 == 3 {
		return 0xc000
	}
	return 0x8000
}

func (qm quattro) PowerOn() Snapshot {
	state := Snapshot{}.withUnknown(quattroPage)
	if qm.size > quattroBlockSize {
		state = state.withUnknown(quattroBlock)
	}

	return state
}

func (qm quattro) Resolve(state Snapshot, address uint16) []Snapshot {
	missing := qm.ReadRegisters(state, address) & state.unknown
	if missing == 0 {
		return nil
	}
	blocks := []byte{state.registers[quattroBlock]}
	if missing&(1<<quattroBlock) != 0 {
		blocks = nil
		for block := range qm.size / quattroBlockSize {
			blocks = append(blocks, byte(block))
		}
	}

	pages := []byte{state.registers[quattroPage]}
	if missing&(1<<quattroPage) != 0 {
		pages = []byte{0, 1, 2, 3}
	}

	var states []Snapshot
	for _, block := range blocks {
		for _, page := range pages {
			resolved := state
			if missing&(1<<quattroBlock) != 0 {
				resolved = resolved.with(quattroBlock, block)
			}

			if missing&(1<<quattroPage) != 0 {
				resolved = resolved.with(quattroPage, page)
			}

			states = append(states, resolved)
		}
	}

	return states
}

func (qm quattro) Seed(index int) Snapshot {
	return Snapshot{}.with(quattroBlock, byte(index/4)).with(quattroPage, byte(index&3))
}

func (qm quattro) SeedCount() int { return qm.size / quattroBankSize }

func (qm quattro) Windows(state Snapshot) windowSet {
	if !state.known(quattroBlock) {
		return windowSet{}
	}
	block := int(state.registers[quattroBlock]) * quattroBlockSize
	windows := windowSet{
		{
			address:   0xc000,
			size:      quattroBankSize,
			romOffset: block + 3*quattroBankSize,
		},
	}
	if state.known(quattroPage) {
		windows[1] = window{
			address:   0x8000,
			size:      quattroBankSize,
			romOffset: block + int(state.registers[quattroPage])*quattroBankSize,
		}
	}

	return windows
}

func (qm quattro) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	return qm.WritePartial(state, address, value, 0xff)
}

func (qm quattro) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if address < 0x8000 {
		return state, false
	}
	register := quattroPage
	bits := byte(3)
	if address < 0xc000 {
		register = quattroBlock
		bits = byte(qm.size/quattroBlockSize - 1)
		value >>= 3
		mask >>= 3
		if qm.aladdin {
			value = value>>1&1 | value<<1&2
			mask = mask>>1&1 | mask<<1&2
		}
	}

	if mask&bits != bits {
		return state.withUnknown(register), true
	}
	return state.with(register, value&bits), true
}

func quattroLayout(cart *cartridge.Cartridge) (quattro, error) {
	size := len(cart.PRG)
	if size < quattroBlockSize || size > 4*quattroBlockSize || size&(size-1) != 0 {
		return quattro{}, fmt.Errorf("invalid Quattro PRG size %d: expected a power of two from 64 to 256 KiB", size)
	}
	if cart.NES2 != nil && cart.NES2.Submapper > 1 {
		return quattro{}, fmt.Errorf("unsupported Quattro submapper %d", cart.NES2.Submapper)
	}

	return quattro{
		size:    size,
		aladdin: cart.NES2 != nil && cart.NES2.Submapper == 1,
	}, nil
}
