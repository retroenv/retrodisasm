package mapper

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
)

// StateID identifies a seed mapping used for static analysis.
type StateID int

// Snapshot is a comparable register state owned by a cartridge's mapping model.
// It includes latches that affect future writes even if the CPU windows agree.
// A register with a set bit in unknown has an undefined value. The model does
// not map the windows that the register selects. A register with a set bit in
// inherited is also unknown, but its value is the value of the caller of the
// analyzed function. A register with a set bit in bound has a known value that
// one caller of the analyzed function supplied. The value is not the value of
// all callers. A register with a set bit in guessed has a value that the
// analysis selected for an unknown register, to read code in its window.
type Snapshot struct {
	registers [8]byte
	unknown   uint8
	inherited uint8
	bound     uint8
	guessed   uint8
}

// Inherited returns the registers that hold the value of the caller.
func (s Snapshot) Inherited() uint8 {
	return s.inherited
}

// StateCount returns the number of seed mappings, without materializing them.
func (m *Mapper) StateCount() int {
	if m.layout == nil {
		return 1
	}
	return m.layout.SeedCount()
}

// SelectState selects a seed mapping before initializing a trace.
func (m *Mapper) SelectState(id StateID) error {
	if id < 0 || int(id) >= m.StateCount() {
		return fmt.Errorf("invalid mapping state %d", id)
	}
	if m.layout != nil {
		m.selectSnapshot(m.layout.Seed(int(id)))
	}

	return nil
}

// Snapshot returns the selected hardware register state.
func (m *Mapper) Snapshot() Snapshot {
	return m.state
}

// Seeds yields initial mappings lazily, without enumerating independent banks.
func (m *Mapper) Seeds() iter.Seq[Snapshot] {
	return func(yield func(Snapshot) bool) {
		for i := range m.StateCount() {
			state := Snapshot{}
			if m.layout != nil {
				state = m.layout.Seed(i)
			}

			if !yield(state) {
				return
			}
		}
	}
}

// PowerOn returns the register state after power-on. Registers that the
// hardware does not initialize are unknown.
func (m *Mapper) PowerOn() Snapshot {
	if m.layout == nil {
		return Snapshot{}
	}
	return m.layout.PowerOn()
}

// ResolveState returns the states that map the address. If an unknown
// register selects the window of the address, the result contains one state
// for each value of the register that maps a different bank. If the address
// is mapped, the result contains only the state.
func (m *Mapper) ResolveState(state Snapshot, address uint16) []Snapshot {
	if _, ok := m.ReadSnapshot(state, address); ok || m.layout == nil {
		return []Snapshot{state}
	}
	// The supported NES layouts map PRG ROM only at $8000 and above.
	// RAM and I/O reads do not need a PRG bank from the caller.
	if address < prgStartAddress {
		return nil
	}
	return m.layout.Resolve(state, address)
}

// Widen returns the join of two states. A register keeps its value if both
// states have the same value. Other registers are unknown. If both values
// came from the caller, the register still inherits the caller's value.
func (m *Mapper) Widen(a, b Snapshot) Snapshot {
	for register := range len(a.registers) {
		bit := uint8(1) << register
		if a.registers[register] != b.registers[register] || (a.unknown^b.unknown|a.inherited^b.inherited)&bit != 0 {
			inherited := (a.inherited | a.bound) & (b.inherited | b.bound) & bit
			a = a.withUnknown(register)
			a.inherited |= inherited

			continue
		}
		a.bound &= b.bound | ^bit
		a.guessed |= b.guessed & bit
	}

	return a
}

// ResolveGuess returns the states that map the address, like ResolveState.
// The registers that get a value are guessed.
func (m *Mapper) ResolveGuess(state Snapshot, address uint16) []Snapshot {
	states := m.ResolveState(state, address)
	for i, candidate := range states {
		states[i].guessed |= state.unknown &^ candidate.unknown
	}

	return states
}

// ForgetGuesses returns the state with unknown values in place of the
// guessed registers that do not select the window of the address. A guess
// only holds the bank of the code that runs in its window. A bound guess
// becomes inherited, because the function did not change that register.
func (m *Mapper) ForgetGuesses(state Snapshot, address uint16) Snapshot {
	for register := range len(state.registers) {
		if state.guessed&(1<<register) == 0 {
			continue
		}
		if _, mapped := m.ReadSnapshot(state.withUnknown(register), address); mapped {
			inherited := state.bound & (1 << register)
			state = state.withUnknown(register)
			state.inherited |= inherited
		}
	}

	return state
}

// ResolveBound returns the states that map the address, like ResolveGuess.
// The registers in mask that get a value are bound, because the value is a
// guess of the unknown value of the caller.
func (m *Mapper) ResolveBound(state Snapshot, address uint16, mask uint8) []Snapshot {
	states := m.ResolveGuess(state, address)
	guessed := mask & state.unknown &^ state.inherited
	for i, candidate := range states {
		states[i].bound |= guessed &^ candidate.unknown
	}

	return states
}

// CommonState returns the power-on state with the value of each bank register
// that has exactly one known value in the states. Other bank registers are
// unknown.
func (m *Mapper) CommonState(states iter.Seq[Snapshot]) Snapshot {
	common := m.PowerOn()
	if m.layout == nil {
		return common
	}

	var values [len(common.registers)]byte
	var found, conflicts uint8
	for state := range states {
		known := m.layout.BankRegisters() &^ state.unknown
		for register := range values {
			bit := uint8(1) << register
			switch {
			case known&bit == 0:
			case found&bit == 0:
				found |= bit
				values[register] = state.registers[register]

			case values[register] != state.registers[register]:
				conflicts |= bit
			}
		}
	}

	for register, value := range values {
		bit := uint8(1) << register
		if found&^conflicts&bit != 0 {
			common = common.with(register, value)
		} else if m.layout.BankRegisters()&bit != 0 {
			common = common.withUnknown(register)
		}
	}

	return common
}

// Inherit returns the state at the start of a called function. The bank
// numbers and latches that are not in keep hold the value of the caller, so
// that callers in different states can share one analysis of the function.
func (m *Mapper) Inherit(state Snapshot, keep uint8) Snapshot {
	if m.layout == nil {
		return state
	}
	for register := range len(state.registers) {
		bit := uint8(1) << register
		if m.layout.InheritRegisters()&bit == 0 || keep&bit != 0 {
			continue
		}
		state = state.withUnknown(register)
		state.inherited |= bit
	}

	return state
}

// Compose returns the state after a return to the caller. The registers that
// the exit state inherits or binds get the value of the caller.
func (m *Mapper) Compose(caller, exit Snapshot) Snapshot {
	for register := range len(exit.registers) {
		bit := uint8(1) << register
		if (exit.inherited|exit.bound)&bit == 0 {
			continue
		}
		exit.registers[register] = caller.registers[register]
		exit.unknown = exit.unknown&^bit | caller.unknown&bit
		exit.inherited = exit.inherited&^bit | caller.inherited&bit
		exit.bound = exit.bound&^bit | caller.bound&bit
		exit.guessed = exit.guessed&^bit | caller.guessed&bit
	}

	return exit
}

// Bind returns the state with the values of the caller in place of the
// inherited registers in mask. A known value of the caller becomes a bound
// value. The state keeps the registers that the caller also inherits.
func (m *Mapper) Bind(state, caller Snapshot, mask uint8) Snapshot {
	for register := range len(state.registers) {
		bit := uint8(1) << register
		if mask&state.inherited&bit == 0 || caller.inherited&bit != 0 {
			continue
		}
		if caller.known(register) {
			state = state.with(register, caller.registers[register])
			state.bound |= bit
			state.guessed |= caller.guessed & bit
		} else {
			state = state.withUnknown(register)
		}
	}

	return state
}

// BoundReadRegisters returns caller-supplied registers that select the ROM
// at address. These values can differ between callers of one analysis.
func (m *Mapper) BoundReadRegisters(state Snapshot, address uint16) uint8 {
	if m.layout == nil || address < prgStartAddress {
		return 0
	}
	return state.bound & m.layout.ReadRegisters(state, address)
}

// Depends returns the inherited registers that select the window of the
// address. The value of the caller is necessary to read the address.
func (m *Mapper) Depends(state Snapshot, address uint16) uint8 {
	if state.inherited == 0 || m.layout == nil || address < prgStartAddress {
		return 0
	}
	if _, mapped := m.ReadSnapshot(state, address); mapped {
		return 0
	}
	return state.inherited & m.layout.ReadRegisters(state, address)
}

// WriteDepends returns the inherited registers that a register write of a
// value with the known bits in mask uses. The value of the caller is
// necessary to know the effect of the write.
func (m *Mapper) WriteDepends(state Snapshot, address uint16, value, mask byte) uint8 {
	if m.layout == nil || state.inherited == 0 {
		return 0
	}
	return state.inherited & m.layout.WriteReads(address, value&mask, mask)
}

// WritePartial returns the effect of a CPU write of a value with unknown
// bits. Only the bits that are set in mask are known. The registers that
// depend on unknown bits become unknown.
// The boolean reports whether the address is a modeled mapper register.
func (m *Mapper) WritePartial(state Snapshot, address uint16, value, mask byte) (Snapshot, bool) {
	if m.layout == nil {
		return state, false
	}
	if m.layout.BusConflicts() == busConflictAND {
		if rom, known := m.ReadSnapshot(state, address); known {
			value &= rom
			mask |= ^rom
		} else {
			mask &= ^value
			value = 0
		}
	}

	return m.layout.WritePartial(state, address, value&mask, mask)
}

// Write returns the effect of a CPU write without mutating an existing trace.
// The boolean reports whether the address is a modeled mapper register.
func (m *Mapper) Write(state Snapshot, address uint16, value byte) (Snapshot, bool) {
	if m.layout == nil {
		return state, false
	}
	return m.layout.Write(state, address, value)
}

// WriteCandidates applies the board's bus-conflict rule. Unknown wiring
// includes both the written value and the value after an AND bus conflict.
func (m *Mapper) WriteCandidates(state Snapshot, address uint16, value byte) iter.Seq[Snapshot] {
	return func(yield func(Snapshot) bool) {
		next, handled := m.Write(state, address, value)
		if !handled {
			return
		}
		if m.layout.BusConflicts() == busConflictAND {
			next, _ = m.WritePartial(state, address, value, 0xff)
			yield(next)
			return
		}
		if !yield(next) || m.layout.BusConflicts() == busConflictNone {
			return
		}
		rom, ok := m.ReadSnapshot(state, address)
		if ok {
			conflict, _ := m.Write(state, address, value&rom)
			if conflict != next {
				yield(conflict)
			}
		}
	}
}

// IsRegister reports addresses whose writes affect the modeled mapper state.
func (m *Mapper) IsRegister(address uint16) bool {
	_, handled := m.Write(m.state, address, 0)
	return handled
}

// ReadSnapshot reads ROM in a register state without allocating analysis views.
func (m *Mapper) ReadSnapshot(state Snapshot, address uint16) (byte, bool) {
	if m.layout == nil {
		index, ok := m.Resolve(address)
		if !ok {
			return 0, false
		}
		return m.banks[0].prg[index], true
	}
	for _, win := range m.layout.Windows(state) {
		index := int(address) - int(win.address)
		if index >= 0 && index < win.size {
			physical := win.romOffset + index
			bnk := m.banks[physical/m.layout.BankSize()]
			return bnk.prg[physical-bnk.romOffset], true
		}
	}

	return 0, false
}

// NewTrace shares immutable ROM and model data while allocating independent views.
func (m *Mapper) NewTrace(state Snapshot) *Mapper {
	next := &Mapper{
		layout:          m.layout,
		ramSize:         m.ramSize,
		addressShifts:   m.addressShifts,
		bankWindowSize:  m.bankWindowSize,
		codeBaseAddress: m.codeBaseAddress,
		banksMapped:     make([]mappedBank, len(m.banksMapped)),
		mapped:          make([]mappedBank, len(m.mapped)),
	}
	for _, bnk := range m.banks {
		next.banks = append(next.banks, &bank{
			storage:     bnk.storage,
			baseAddress: bnk.baseAddress,
			hasVectors:  bnk.hasVectors,
		})
	}

	for i, mapped := range m.banksMapped {
		mapped.bank = next.banks[mapped.id]
		next.banksMapped[i] = mapped
	}

	if m.layout == nil {
		next.banks[0].initializeOffsets()
		next.banks[0].mapped = true
		next.mapped[0] = mappedBank{bank: next.banks[0]}
	} else {
		next.selectSnapshot(state)
	}

	return next
}

// Resolve returns the physical ROM offset for an address in the selected mapping.
func (m *Mapper) Resolve(address uint16) (int, bool) {
	if m.bankWindowSize == 0 {
		index := int(address) - int(m.codeBaseAddress)
		return index, index >= 0 && index < len(m.banks[0].prg)
	}
	mapped := m.mapped[int(address)/m.bankWindowSize]
	if mapped.bank == nil || mapped.bank == m.void {
		return 0, false
	}
	return mapped.bank.romOffset + mapped.dataStart + int(address)%m.bankWindowSize, true
}

// IsMapped reports whether known bank registers map the address to ROM.
// Single bank systems map all addresses.
func (m *Mapper) IsMapped(address uint16) bool {
	if m.bankWindowSize == 0 {
		return true
	}
	bnk := m.mapped[int(address)/m.bankWindowSize].bank
	return bnk != nil && bnk != m.void
}

func (m *Mapper) selectSnapshot(state Snapshot) {
	m.state = state
	m.selectMapping(m.Mapping(state))
}

// selectMapping maps the windows of the mapping. The windows that the
// mapping does not map are mapped to the void bank.
func (m *Mapper) selectMapping(mapping Mapping) {
	clear(m.mapped)
	m.views = nil
	for _, bnk := range m.banks {
		bnk.mapped = false
	}

	for address := 0; address < 0x10000; address += m.bankWindowSize {
		romOffset := mapping[address/mappingWindowSize]
		if romOffset < 0 {
			continue
		}
		mapped := m.banksMapped[romOffset/m.bankWindowSize]
		origin := uint16(address) - uint16(mapped.dataStart)
		if len(m.banks) > 1 && origin != mapped.bank.baseAddress {
			mapped.bank = m.alternateView(mapped.bank, origin)
		}

		mapped.bank.initializeOffsets()
		mapped.bank.mapped = true
		m.setMappedBank(uint16(address), mapped)
	}

	m.mapVoid()
}

// mapVoid maps the PRG windows that unknown registers select to a bank that
// is not part of the output. The analysis does not trace code in it, and
// references to it stay numeric.
func (m *Mapper) mapVoid() {
	for address := prgStartAddress; address < 0x10000; address += m.bankWindowSize {
		window := address / m.bankWindowSize
		if m.mapped[window].bank != nil {
			continue
		}
		if m.void == nil {
			m.void = newBank(make([]byte, m.bankWindowSize))
			m.void.initializeOffsets()
		}

		m.mapped[window] = mappedBank{
			bank: m.void,
			id:   voidBankID,
		}
	}
}

func (m *Mapper) alternateView(physical *bank, origin uint16) *bank {
	for _, view := range m.views {
		if view.id == physical.id && view.baseAddress == origin {
			return view
		}
	}

	view := &bank{
		storage:     physical.storage,
		baseAddress: origin,
		hasVectors:  int(origin)+len(physical.prg) == 0x10000,
	}
	m.views = append(m.views, view)

	return view
}

// known reports whether the register has a defined value.
func (s Snapshot) known(register int) bool {
	return s.unknown&(1<<register) == 0
}

// with returns the state with a defined value for the register.
func (s Snapshot) with(register int, value byte) Snapshot {
	s.registers[register] = value
	s.unknown &^= 1 << register
	s.inherited &^= 1 << register
	s.bound &^= 1 << register
	s.guessed &^= 1 << register

	return s
}

// withUnknown returns the state with an undefined value for the register.
// The value is cleared, so that equal knowledge gives equal states.
func (s Snapshot) withUnknown(register int) Snapshot {
	s.registers[register] = 0
	s.unknown |= 1 << register
	s.inherited &^= 1 << register
	s.bound &^= 1 << register
	s.guessed &^= 1 << register

	return s
}

// withUnknownRegisters returns the state with undefined values for the
// registers in mask.
func (s Snapshot) withUnknownRegisters(mask uint8) Snapshot {
	for register := range len(s.registers) {
		if mask&(1<<register) != 0 {
			s = s.withUnknown(register)
		}
	}

	return s
}

// keepRegisters returns a state with the known values of the registers in
// mask. Other registers are unknown. The result has no register flags.
func (s Snapshot) keepRegisters(mask uint8) Snapshot {
	kept := Snapshot{}
	for register := range len(s.registers) {
		if mask&(1<<register) == 0 || !s.known(register) {
			kept = kept.withUnknown(register)
		} else {
			kept = kept.with(register, s.registers[register])
		}
	}

	return kept
}

// withKnownRegisters returns the state with the known values of other in
// place of the registers in mask.
func (s Snapshot) withKnownRegisters(mask uint8, other Snapshot) Snapshot {
	for register := range len(s.registers) {
		if mask&(1<<register) != 0 && other.known(register) {
			s = s.with(register, other.registers[register])
		}
	}

	return s
}

// CompareSnapshots orders two states by their registers and register flags.
func CompareSnapshots(a, b Snapshot) int {
	return cmp.Or(
		slices.Compare(a.registers[:], b.registers[:]),
		cmp.Compare(a.unknown, b.unknown),
		cmp.Compare(a.inherited, b.inherited),
		cmp.Compare(a.bound, b.bound),
		cmp.Compare(a.guessed, b.guessed),
	)
}

// resolveRegister returns one state for each value of an unknown register
// that selects one of count banks. A known register gives only the state.
func resolveRegister(state Snapshot, register, count int) []Snapshot {
	if state.known(register) {
		return []Snapshot{state}
	}
	states := make([]Snapshot, 0, count)
	for bank := range count {
		states = append(states, state.with(register, byte(bank)))
	}

	return states
}
