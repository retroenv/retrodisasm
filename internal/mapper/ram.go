package mapper

import "github.com/retroenv/retrogolib/arch/system/nes/cartridge"

// RAMAccess describes the access to a RAM address in one mapper state.
type RAMAccess uint8

const (
	RAMRead RAMAccess = 1 << iota
	RAMWrite
	RAMUnknown
)

// RAM returns a physical RAM offset and its access permissions. Internal RAM
// uses offsets $0000-$07FF. Cartridge RAM starts at offset $0800.
func (m *Mapper) RAM(state Snapshot, address uint16) (uint16, RAMAccess) {
	if address < 0x2000 {
		return address & 0x7ff, RAMRead | RAMWrite
	}
	if address < 0x6000 || address >= 0x8000 || m.ramSize == 0 {
		return 0, 0
	}
	offset := 0x800 + (address-0x6000)%m.ramSize
	switch model := m.layout.(type) {
	case mmc1:
		return offset, model.ramAccess(state)

	case mmc3:
		if !state.known(mmc3RAM) {
			return offset, RAMUnknown
		}
		value := state.registers[mmc3RAM]
		if value&0x80 == 0 {
			return offset, 0
		}
		if value&0x40 != 0 {
			return offset, RAMRead
		}
	}

	return offset, RAMRead | RAMWrite
}

func (mm mmc1) ramAccess(state Snapshot) RAMAccess {
	if state.known(mmc1RAM) && state.registers[mmc1RAM] != 0 {
		return 0
	}
	if !state.known(mmc1RAM) {
		return RAMUnknown
	}
	if !mm.snrom {
		return RAMRead | RAMWrite
	}
	if !state.known(mmc1RAMCHR0) {
		return RAMUnknown
	}
	// In 4 KiB CHR mode, PPU A12 selects the RAM enable signal. Without
	// PPU state, both CHR registers must give the same RAM permission.
	if !state.known(mmc1CHRMode) || state.registers[mmc1CHRMode] != 0 {
		if !state.known(mmc1RAMCHR1) || state.registers[mmc1RAMCHR0] != state.registers[mmc1RAMCHR1] {
			return RAMUnknown
		}
	}

	if state.registers[mmc1RAMCHR0] != 0 {
		return 0
	}
	return RAMRead | RAMWrite
}

func (mm mmc1) ramPowerOn(state Snapshot) Snapshot {
	if mm.snrom {
		state = state.withUnknown(mmc1CHRMode).withUnknown(mmc1RAMCHR0).withUnknown(mmc1RAMCHR1)
	}

	return state
}

func (mm mmc1) writeRAMControl(state Snapshot, address uint16, value byte, known bool) Snapshot {
	register := -1
	if address >= 0xe000 {
		register = mmc1RAM
	} else if mm.snrom {
		switch address & 0xe000 {
		case 0x8000:
			register = mmc1CHRMode
		case 0xa000:
			register = mmc1RAMCHR0
		case 0xc000:
			register = mmc1RAMCHR1
		}
	}

	if register < 0 {
		return state
	}
	if !known {
		return state.withUnknown(register)
	}
	return state.with(register, value&0x10)
}

// cartridgeRAMSize accepts one unbanked RAM chip. Larger or board-specific
// RAM layouts need their own mapping model.
func cartridgeRAMSize(cart *cartridge.Cartridge) uint16 {
	switch cart.Mapper {
	case 0, 1, 3, 4, 9, 10:
	case 34:
		if !nina001Board(cart) {
			return 0
		}

	default:
		return 0
	}

	size := int(cart.RAM) * 0x2000
	if cart.NES2 != nil {
		if cart.NES2.Submapper != 0 && cart.Mapper != 34 {
			return 0
		}
		size = cart.NES2.RAMSizes.PRGVolatile + cart.NES2.RAMSizes.PRGNonvolatile
	} else if size == 0 {
		switch cart.Mapper {
		case 1, 4, 9, 10, 34:
			size = 0x2000
		}
	}

	if size == 0 || size > 0x2000 || size&(size-1) != 0 {
		return 0
	}
	return uint16(size)
}
