package mapper

const (
	mmc1Control = iota
	mmc1PRG
	mmc1Shift
	mmc1Count
	mmc1RAM
	mmc1CHRMode
	mmc1RAMCHR0
	mmc1RAMCHR1
)

// mmc1BankSize is the size of one PRG bank. The 32 KiB mode maps two banks.
const mmc1BankSize = 0x4000

// mmc1Modes are the control register values with different PRG layouts:
// one 32 KiB bank, a fixed first bank, and a fixed last bank.
var mmc1Modes = []byte{0x00, 0x08, 0x0c}

// mmc1 models standard MMC1 PRG wiring up to 256 KiB. Larger boards reuse CHR
// register bits for PRG address lines and require separate board models.
type mmc1 struct {
	size  int
	snrom bool
}

func (mm mmc1) BankRegisters() uint8 { return 1<<mmc1Control | 1<<mmc1PRG }

func (mm mmc1) InheritRegisters() uint8 { return 1<<mmc1PRG | 1<<mmc1Shift | 1<<mmc1Count }

func (mm mmc1) ReadRegisters(state Snapshot, address uint16) uint8 {
	if address < 0x8000 {
		return 0
	}
	if !state.known(mmc1Control) {
		return 1<<mmc1Control | 1<<mmc1PRG
	}
	mode := (state.registers[mmc1Control] >> 2) & 3
	if mode == 2 && address < 0xc000 || mode == 3 && address >= 0xc000 {
		return 0
	}
	return 1 << mmc1PRG
}

// WriteReads returns the serial latch for serial writes. A reset write does
// not use the latch.
func (mm mmc1) WriteReads(address uint16, value, mask byte) uint8 {
	if address < 0x8000 || mask&value&0x80 != 0 {
		return 0
	}
	return 1<<mmc1Shift | 1<<mmc1Count
}

func (mm mmc1) BankSize() int { return mmc1BankSize }

func (mm mmc1) BusConflicts() busConflict { return busConflictNone }

func (mm mmc1) Origin(bank int) uint16 {
	if bank == mm.size/mmc1BankSize-1 {
		return 0xc000
	}
	return 0x8000
}

// PowerOn returns the fixed last bank mode with an unknown PRG bank. The
// serial latch is empty, because programs reset it before they use it.
func (mm mmc1) PowerOn() Snapshot {
	return mm.ramPowerOn(Snapshot{registers: [8]byte{0x0c}}.withUnknown(mmc1PRG))
}

func (mm mmc1) Resolve(state Snapshot, address uint16) []Snapshot {
	modes := mmc1Modes
	if state.known(mmc1Control) {
		modes = []byte{state.registers[mmc1Control]}
	}

	var states []Snapshot
	for _, mode := range modes {
		candidate := state.with(mmc1Control, mode)
		if mm.maps(candidate, address) {
			states = append(states, candidate)
			continue
		}
		if candidate.known(mmc1PRG) {
			continue
		}

		step := 1
		if mode < 0x08 {
			step = 2 // 32 KiB mode ignores the low bank bit
		}

		for bank := 0; bank < mm.size/mmc1BankSize; bank += step {
			states = append(states, candidate.with(mmc1PRG, byte(bank)))
		}
	}

	return states
}

func (mm mmc1) maps(state Snapshot, address uint16) bool {
	for _, win := range mm.Windows(state) {
		if address >= win.address && int(address) < int(win.address)+win.size {
			return true
		}
	}

	return false
}

func (mm mmc1) Seed(index int) Snapshot {
	return mm.ramPowerOn(Snapshot{registers: [8]byte{0x0c, byte(index)}})
}

func (mm mmc1) SeedCount() int { return mm.size / mmc1BankSize }

func (mm mmc1) Windows(state Snapshot) windowSet {
	if !state.known(mmc1Control) {
		return windowSet{}
	}

	bank := int(state.registers[mmc1PRG]&0x0f) % (mm.size / mmc1BankSize)
	known := state.known(mmc1PRG)

	switch (state.registers[mmc1Control] >> 2) & 3 {
	case 0, 1:
		if !known {
			return windowSet{}
		}
		return windowSet{
			{
				address:   0x8000,
				size:      0x8000,
				romOffset: (bank &^ 1) * mmc1BankSize,
			},
		}

	case 2:
		first := window{
			address: 0x8000,
			size:    mmc1BankSize,
		}
		if !known {
			return windowSet{first}
		}
		return windowSet{
			first,
			{
				address:   0xc000,
				size:      mmc1BankSize,
				romOffset: bank * mmc1BankSize,
			},
		}

	default:
		last := window{
			address:   0xc000,
			size:      mmc1BankSize,
			romOffset: mm.size - mmc1BankSize,
		}
		if !known {
			return windowSet{last}
		}
		return windowSet{
			{
				address:   0x8000,
				size:      mmc1BankSize,
				romOffset: bank * mmc1BankSize,
			},
			last,
		}
	}
}

func (mm mmc1) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if address < 0x8000 {
		return state, false
	}
	if value&0x80 != 0 {
		state = state.with(mmc1Shift, 0)
		state.registers[mmc1Count] = 0
		if state.known(mmc1Control) {
			state.registers[mmc1Control] |= 0x0c
		} else {
			state = state.with(mmc1Control, 0x0c)
		}

		return state, true
	}
	if state.known(mmc1Shift) {
		state.registers[mmc1Shift] |= (value & 1) << state.registers[mmc1Count]
	}

	return mm.shift(state, address), true
}

// WritePartial writes a value with unknown bits. Only bit 0 (the serial bit)
// and bit 7 (the reset) have an effect. If bit 7 is unknown, the write is a
// serial write, because programs reset the serial latch with an immediate value.
func (mm mmc1) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if address < 0x8000 {
		return state, false
	}
	if mask&1 != 0 || mask&value&0x80 != 0 {
		return mm.Write(state, address, value)
	}
	return mm.shift(state.withUnknown(mmc1Shift), address), true
}

// shift counts a serial write. The fifth write copies the latch to the
// register that the address selects.
func (mm mmc1) shift(state Snapshot, address uint16) Snapshot {
	state.registers[mmc1Count]++
	if state.registers[mmc1Count] < 5 {
		return state
	}

	known := state.known(mmc1Shift)
	value := state.registers[mmc1Shift]
	state = mm.writeRAMControl(state, address, value, known)
	register := -1
	switch address & 0xe000 {
	case 0x8000:
		register = mmc1Control
		value &= 0x0c

	case 0xe000:
		register = mmc1PRG
		value &= byte(mm.size/mmc1BankSize - 1)
	}

	if register >= 0 {
		if known {
			state = state.with(register, value)
		} else {
			state = state.withUnknown(register)
		}
	}

	state = state.with(mmc1Shift, 0)
	state.registers[mmc1Count] = 0

	return state
}
