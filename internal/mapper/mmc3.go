package mapper

// The bank select register is split into the register that the next bank data
// write targets and the PRG swap mode, so that each part can be unknown.
const (
	mmc3Target = iota
	mmc3R6
	mmc3R7
	mmc3Swap
	mmc3RAM
)

const (
	mmc3SwapMode = 0x40
	mmc3BankSize = 0x2000
)

type mmc3 struct {
	size int
}

func (mm mmc3) BankRegisters() uint8 { return 1<<mmc3R6 | 1<<mmc3R7 | 1<<mmc3Swap }

func (mm mmc3) InheritRegisters() uint8 { return 1<<mmc3Target | 1<<mmc3R6 | 1<<mmc3R7 }

func (mm mmc3) ReadRegisters(state Snapshot, address uint16) uint8 {
	if address < 0x8000 || address >= 0xe000 {
		return 0
	}
	if address >= 0xa000 && address < 0xc000 {
		return 1 << mmc3R7
	}
	if !state.known(mmc3Swap) {
		return 1<<mmc3Swap | 1<<mmc3R6
	}
	if (address < 0xa000) == (state.registers[mmc3Swap] == 0) {
		return 1 << mmc3R6
	}
	return 0
}

// WriteReads returns the bank select target for bank data writes.
func (mm mmc3) WriteReads(address uint16, _, _ byte) uint8 {
	if address&0xe001 == 0x8001 {
		return 1 << mmc3Target
	}
	return 0
}

func (mm mmc3) BankSize() int { return mmc3BankSize }

func (mm mmc3) BusConflicts() busConflict { return busConflictNone }

func (mm mmc3) Origin(bank int) uint16 {
	switch bank {
	case mm.size/mmc3BankSize - 1:
		return 0xe000
	case mm.size/mmc3BankSize - 2:
		return 0xc000
	default:
		return 0x8000
	}
}

// PowerOn returns unknown bank registers. Only the last bank at $E000 is
// fixed by the hardware.
func (mm mmc3) PowerOn() Snapshot {
	var state Snapshot
	for _, register := range []int{mmc3Target, mmc3R6, mmc3R7, mmc3Swap, mmc3RAM} {
		state = state.withUnknown(register)
	}

	return state
}

func (mm mmc3) Resolve(state Snapshot, address uint16) []Snapshot {
	count := mm.size / mmc3BankSize

	if address >= 0xa000 && address < 0xc000 {
		return resolveRegister(state, mmc3R7, count)
	}

	modes := []byte{0, mmc3SwapMode}
	if state.known(mmc3Swap) {
		modes = []byte{state.registers[mmc3Swap]}
	}

	var states []Snapshot
	for _, mode := range modes {
		candidate := state.with(mmc3Swap, mode)
		// The swap mode selects whether the window holds R6 or the
		// second-last bank.
		if (address < 0xa000) == (mode == 0) {
			states = append(states, resolveRegister(candidate, mmc3R6, count)...)
		} else {
			states = append(states, candidate)
		}
	}

	return states
}

func (mm mmc3) Seed(index int) Snapshot {
	// Cover each independently selectable bank without a Cartesian product.
	// Register writes discover combinations that the traced program requests.
	count := mm.size / mmc3BankSize
	state := Snapshot{registers: [8]byte{0, 0, 1}}
	if index < count {
		state.registers[mmc3R6] = byte(index)
	} else {
		state.registers[mmc3R7] = byte(index - count)
	}

	return state.withUnknown(mmc3RAM)
}

func (mm mmc3) SeedCount() int { return 2 * (mm.size / mmc3BankSize) }

func (mm mmc3) Windows(state Snapshot) windowSet {
	windows := windowSet{
		{
			address:   0xe000,
			size:      mmc3BankSize,
			romOffset: mm.size - mmc3BankSize,
		},
	}
	if state.known(mmc3R7) {
		windows[1] = window{
			address:   0xa000,
			size:      mmc3BankSize,
			romOffset: int(state.registers[mmc3R7]) * mmc3BankSize,
		}
	}

	if !state.known(mmc3Swap) {
		return windows
	}

	switchable := uint16(0x8000)
	fixedAddress := uint16(0xc000)
	if state.registers[mmc3Swap] != 0 {
		switchable, fixedAddress = fixedAddress, switchable
	}

	windows[2] = window{
		address:   fixedAddress,
		size:      mmc3BankSize,
		romOffset: mm.size - 2*mmc3BankSize,
	}
	if state.known(mmc3R6) {
		windows[3] = window{
			address:   switchable,
			size:      mmc3BankSize,
			romOffset: int(state.registers[mmc3R6]) * mmc3BankSize,
		}
	}

	return windows
}

func (mm mmc3) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	switch address & 0xe001 {
	case 0xa001:
		state = state.with(mmc3RAM, value&0xc0)

	case 0x8000:
		state = state.with(mmc3Target, value&7)
		state = state.with(mmc3Swap, value&mmc3SwapMode)

	case 0x8001:
		value &= byte(mm.size/mmc3BankSize - 1)
		if register, ok := mmc3DataTarget(state); ok {
			state = state.with(register, value)
		}

	default:
		return state, false
	}

	return state, true
}

// WritePartial writes a value with unknown bits.
//
// Programs keep the PRG swap mode constant, and they restore the bank select
// register from RAM before CHR bank writes. Thus a bank select write keeps a
// known swap mode if the mode bit is unknown, and a bank data write with an
// unknown target does not change the PRG banks. Without these assumptions,
// each such write would select all banks of the ROM.
func (mm mmc3) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	switch address & 0xe001 {
	case 0xa001:
		if mask&0xc0 == 0xc0 {
			return mm.Write(state, address, value)
		}
		return state.withUnknown(mmc3RAM), true

	case 0x8000:
		if mask&7 == 7 {
			state = state.with(mmc3Target, value&7)
		} else {
			state = state.withUnknown(mmc3Target)
		}

		if mask&mmc3SwapMode != 0 {
			state = state.with(mmc3Swap, value&mmc3SwapMode)
		}

	case 0x8001:
		bits := byte(mm.size/mmc3BankSize - 1)
		if mask&bits == bits {
			return mm.Write(state, address, value)
		}
		if register, ok := mmc3DataTarget(state); ok {
			state = state.withUnknown(register)
		}

	default:
		return state, false
	}

	return state, true
}

// mmc3DataTarget returns the PRG register that a bank data write changes.
func mmc3DataTarget(state Snapshot) (int, bool) {
	if !state.known(mmc3Target) {
		return 0, false
	}
	switch state.registers[mmc3Target] {
	case 6:
		return mmc3R6, true
	case 7:
		return mmc3R7, true
	default:
		return 0, false
	}
}
