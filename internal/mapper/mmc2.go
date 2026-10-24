package mapper

const mmc2Bank = 0

// mmc2 models MMC2 and MMC4 PRG banks. CHR latch changes do not change PRG.
// MMC2 selects one 8 KiB bank; MMC4 selects one 16 KiB bank.
type mmc2 struct {
	size     int
	bankSize int
}

func (mm mmc2) BankRegisters() uint8 { return 1 << mmc2Bank }

func (mm mmc2) InheritRegisters() uint8 { return mm.BankRegisters() }

func (mm mmc2) ReadRegisters(_ Snapshot, address uint16) uint8 {
	if address < 0x8000 || int(address) >= 0x8000+mm.bankSize {
		return 0
	}
	return 1 << mmc2Bank
}

func (mm mmc2) WriteReads(uint16, byte, byte) uint8 { return 0 }

func (mm mmc2) BankSize() int { return mm.bankSize }

func (mm mmc2) BusConflicts() busConflict { return busConflictNone }

func (mm mmc2) Origin(bank int) uint16 {
	fixedSize := 0x8000 - mm.bankSize
	if bank*mm.bankSize >= mm.size-fixedSize {
		return uint16(0x10000 - (mm.size - bank*mm.bankSize))
	}
	return 0x8000
}

func (mm mmc2) PowerOn() Snapshot {
	return Snapshot{}.withUnknown(mmc2Bank)
}

func (mm mmc2) Resolve(state Snapshot, address uint16) []Snapshot {
	if state.known(mmc2Bank) || address < 0x8000 || int(address) >= 0x8000+mm.bankSize {
		return nil
	}
	states := make([]Snapshot, 0, mm.SeedCount())
	for bank := range mm.SeedCount() {
		states = append(states, state.with(mmc2Bank, byte(bank)))
	}

	return states
}

func (mm mmc2) Seed(index int) Snapshot {
	return Snapshot{}.with(mmc2Bank, byte(index))
}

func (mm mmc2) SeedCount() int { return mm.size / mm.bankSize }

func (mm mmc2) Windows(state Snapshot) windowSet {
	fixedSize := 0x8000 - mm.bankSize
	windows := windowSet{
		{
			address:   uint16(0x8000 + mm.bankSize),
			size:      fixedSize,
			romOffset: mm.size - fixedSize,
		},
	}
	if state.known(mmc2Bank) {
		windows[1] = window{
			address:   0x8000,
			size:      mm.bankSize,
			romOffset: int(state.registers[mmc2Bank]) * mm.bankSize,
		}
	}

	return windows
}

func (mm mmc2) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if address&0xf000 != 0xa000 {
		return state, false
	}
	return state.with(mmc2Bank, value&byte(mm.SeedCount()-1)), true
}

func (mm mmc2) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if address&0xf000 != 0xa000 {
		return state, false
	}
	bits := byte(mm.SeedCount() - 1)
	if mask&bits == bits {
		return mm.Write(state, address, value)
	}
	return state.withUnknown(mmc2Bank), true
}
