package mapper

type banking uint8

const (
	fixed banking = iota
	switchLower
	switchWhole
	switchUpper
)

const (
	// simpleBank is the register that holds the selected bank. Its value uses
	// the first two register bytes.
	simpleBank = 0

	// upperRegister decodes a bank latch at $C000-$FFFF as register mask and
	// register base.
	upperRegister = 0xc000
)

type simpleModel struct {
	size int
	mode banking

	// bankMask and bankShift select PRG bits when a mask is set.
	bankMask  byte
	bankShift byte

	// An address is a register if address&registerMask equals registerBase.
	// A zero mask selects all addresses from $8000 to $FFFF.
	registerMask uint16
	registerBase uint16
	conflicts    busConflict
}

// BankRegisters returns the registers that can select different PRG banks.
func (sm simpleModel) BankRegisters() uint8 {
	if sm.mode == fixed || sm.SeedCount() == 1 {
		return 0
	}
	return 3
}

func (sm simpleModel) InheritRegisters() uint8 { return sm.BankRegisters() }

func (sm simpleModel) ReadRegisters(_ Snapshot, address uint16) uint8 {
	if address < 0x8000 || sm.mode == switchLower && address >= 0xc000 ||
		sm.mode == switchUpper && address < 0xc000 {

		return 0
	}
	return sm.BankRegisters()
}

func (sm simpleModel) WriteReads(address uint16, value, mask byte) uint8 {
	if sm.conflicts != busConflictAND || !sm.isRegister(address) {
		return 0
	}
	bits := byte(sm.SeedCount()-1) << sm.bankShift
	if (value|^mask)&bits != 0 {
		return sm.ReadRegisters(Snapshot{}, address)
	}
	return 0
}

func (sm simpleModel) BankSize() int {
	if sm.mode == fixed {
		return sm.size
	}
	if sm.mode == switchLower || sm.mode == switchUpper {
		return 0x4000
	}
	return 0x8000
}

func (sm simpleModel) BusConflicts() busConflict {
	if sm.mode == fixed {
		return busConflictNone
	}
	return sm.conflicts
}

func (sm simpleModel) Origin(bank int) uint16 {
	if sm.mode == switchUpper && bank != 0 {
		return 0xc000
	}
	if sm.mode == switchLower && bank == sm.SeedCount()-1 || sm.size == 0x4000 {
		return 0xc000
	}
	return 0x8000
}

// PowerOn returns an unknown bank register, because the hardware does not
// initialize it. A single PRG bank has one fixed mapping.
func (sm simpleModel) PowerOn() Snapshot {
	if sm.BankRegisters() == 0 {
		return sm.Seed(0)
	}
	return Snapshot{}.withUnknown(simpleBank)
}

func (sm simpleModel) Resolve(state Snapshot, _ uint16) []Snapshot {
	if state.known(simpleBank) {
		return nil
	}
	states := make([]Snapshot, 0, sm.SeedCount())
	for bank := range sm.SeedCount() {
		states = append(states, sm.Seed(bank))
	}

	return states
}

func (sm simpleModel) Seed(index int) Snapshot {
	return Snapshot{registers: [8]byte{byte(index), byte(index >> 8)}}
}

func (sm simpleModel) SeedCount() int {
	return sm.size / sm.BankSize()
}

func (sm simpleModel) Windows(state Snapshot) windowSet {
	off := (int(state.registers[0]) | int(state.registers[1])<<8) * sm.BankSize()
	switch sm.mode {
	case switchLower:
		fixedBank := window{
			address:   0xc000,
			size:      0x4000,
			romOffset: sm.size - 0x4000,
		}
		if !state.known(simpleBank) {
			return windowSet{fixedBank}
		}
		return windowSet{
			{
				address:   0x8000,
				size:      0x4000,
				romOffset: off,
			},
			fixedBank,
		}

	case switchWhole:
		if !state.known(simpleBank) {
			return windowSet{}
		}
		return windowSet{
			{
				address:   0x8000,
				size:      0x8000,
				romOffset: off,
			},
		}

	case switchUpper:
		fixedBank := window{
			address: 0x8000,
			size:    0x4000,
		}
		if !state.known(simpleBank) {
			return windowSet{fixedBank}
		}
		return windowSet{
			fixedBank,
			{
				address:   0xc000,
				size:      0x4000,
				romOffset: off,
			},
		}

	default:
		return sm.fixedWindows()
	}
}

func (sm simpleModel) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if !sm.isRegister(address) {
		return state, false
	}
	if sm.mode == switchWhole || sm.bankMask != 0 {
		value = value >> sm.bankShift & sm.bankMask
	}

	return sm.Seed(int(value) % sm.SeedCount()), true
}

func (sm simpleModel) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if !sm.isRegister(address) {
		return state, false
	}
	// The bank number is known if the write sets all bits that select a bank.
	count := sm.SeedCount()
	bits := byte(count - 1)
	if sm.mode == switchWhole || sm.bankMask != 0 {
		bits = (bits & sm.bankMask) << sm.bankShift
	}

	if count <= 0x100 && count&(count-1) == 0 && mask&bits == bits {
		return sm.Write(state, address, value)
	}
	return Snapshot{}.withUnknown(simpleBank), true
}

func (sm simpleModel) isRegister(address uint16) bool {
	if sm.mode == fixed {
		return false
	}
	if sm.registerMask == 0 {
		return address >= prgStartAddress
	}
	return address&sm.registerMask == sm.registerBase
}

// fixedWindows maps all PRG ROM. A 16 KiB PRG ROM is mirrored at $C000.
func (sm simpleModel) fixedWindows() windowSet {
	windows := windowSet{
		{
			address: 0x8000,
			size:    sm.size,
		},
	}
	if sm.size == 0x4000 {
		windows[1] = window{
			address: 0xc000,
			size:    sm.size,
		}
	}

	return windows
}
