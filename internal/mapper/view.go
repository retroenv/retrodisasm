package mapper

import (
	"cmp"
	"maps"
	"slices"

	"github.com/retroenv/retrogolib/set"
)

// View is the code of one physical bank at one CPU origin. The static
// analysis of a view maps only the windows that are equal in all states that
// the code of the view runs in. Other windows are unmapped, so that the
// analysis does not decode code with a bank that the program does not select.
type View struct {
	Bank   int    // physical bank number
	Origin uint16 // CPU address of the first byte of the bank

	Mapping Mapping  // windows that all states of the view map equally
	State   Snapshot // bank registers that all states of the view have

	Handlers      []uint16              // starts of known reset and interrupt handlers
	RAMInterrupts []RAMInterruptProgram // RAM interrupt prefixes that end with an absolute JMP
	Entries       []uint16              // addresses where the code of the view starts
	Calls         []uint16              // addresses of called functions
	Hints         []uint16              // addresses of code that an emulator executed
	Retained      []uint16              // known entries from earlier exploration rounds
	Code          []uint16              // addresses of all explored instructions
	KnownCode     []uint16              // instructions reached without a guessed path
	EntryOnly     []uint16              // marked boundaries without instruction analysis
	// Speculative entries come from guessed paths. They do not split code
	// that the static analysis reaches from other entries.
	Speculative []uint16
	// RetainedSpeculative holds earlier guesses. Current guesses run first.
	RetainedSpeculative []uint16

	// Known is the number of instructions reached without a guessed path.
	// Code reached through a guessed bank can be data.
	Known int

	// Modes are the values of the mode registers of the states of the
	// view, without unknown and guessed values, in ascending order.
	Modes []Snapshot
}

// ViewKey identifies a bank view.
type ViewKey struct {
	Bank   int
	Origin uint16
}

// LocationKind tells how the exploration reached an instruction.
type LocationKind uint8

const (
	// CodeLocation is an instruction that the exploration decoded.
	CodeLocation LocationKind = iota
	// SpeculativeCodeLocation is code reached through a guessed path.
	SpeculativeCodeLocation
	// SpeculativeLocation is a continuation that depends on a bank guess.
	SpeculativeLocation
	// SpeculativeCallLocation is a call reached through a guessed path.
	SpeculativeCallLocation
	// HintLocation is the start of code that an emulator executed. The
	// static analysis follows it after the code that it reaches from the
	// entries, so that the hint does not start a new function in known code.
	HintLocation
	// EntryLocation is the start of code that the static analysis does not
	// reach from other code of the view.
	EntryLocation
	// CallLocation is the start of a called function.
	CallLocation
	// HandlerLocation is the start of a reset or interrupt handler.
	HandlerLocation
)

// Key returns the identity of the view.
func (v View) Key() ViewKey {
	return ViewKey{
		Bank:   v.Bank,
		Origin: v.Origin,
	}
}

type viewData struct {
	view View
	// open has a bit for each window that no state of the view maps yet,
	// because the callers supply its bank.
	open             uint8
	handlers         set.Set[uint16]
	entries          set.Set[uint16]
	calls            set.Set[uint16]
	hints            set.Set[uint16]
	code             set.Set[uint16]
	instructions     set.Set[uint16]
	known            set.Set[uint16]   // code in states that select the bank without a guess
	modes            set.Set[Snapshot] // known and not guessed mode values of the states
	speculative      set.Set[uint16]
	speculativeCalls set.Set[uint16]
}

// ViewBuilder groups the explored locations of a program by bank view. The
// result depends on the order of the locations: the first state of a view
// sets the bound and guessed registers of the view state and the banks of
// the open windows. Add the locations in a fixed order.
type ViewBuilder struct {
	mem      *Mapper
	views    map[ViewKey]*viewData
	mappings map[Snapshot]Mapping
	hints    []Entry // hints that are added when the views are returned
}

// NewViewBuilder returns an empty view builder.
func (m *Mapper) NewViewBuilder() *ViewBuilder {
	return &ViewBuilder{
		mem:      m,
		views:    make(map[ViewKey]*viewData),
		mappings: make(map[Snapshot]Mapping),
	}
}

// Mapping returns the mapping of a state. It keeps the result for later calls.
func (b *ViewBuilder) Mapping(state Snapshot) Mapping {
	mapping, ok := b.mappings[state]
	if !ok {
		mapping = b.mem.Mapping(state)
		b.mappings[state] = mapping
	}

	return mapping
}

// Add adds an instruction address in a state. Addresses that the state does
// not map are ignored. Hints are added when the views are returned.
func (b *ViewBuilder) Add(state Snapshot, address uint16, kind LocationKind) {
	if b.mem.layout == nil {
		return
	}
	if kind == HintLocation {
		b.hints = append(b.hints, Entry{
			State:   state,
			Address: address,
		})
		return
	}
	b.add(state, address, kind)
}

// Views returns the views, ordered by bank and origin.
func (b *ViewBuilder) Views() []View {
	b.addHints()
	views := make([]View, 0, len(b.views))
	for _, data := range b.views {
		view := data.view
		view.Handlers = slices.Sorted(maps.Keys(data.handlers))
		view.Entries = slices.Sorted(maps.Keys(data.entries))
		calls := maps.Clone(data.calls)
		for address := range data.speculativeCalls {
			calls.Add(address)
		}

		view.Calls = slices.Sorted(maps.Keys(calls))
		view.Hints = slices.Sorted(maps.Keys(data.hints))
		view.Code = slices.Sorted(maps.Keys(data.code))
		view.EntryOnly = slices.DeleteFunc(slices.Clone(view.Code), data.instructions.Contains)
		view.KnownCode = slices.Sorted(maps.Keys(data.known))
		view.Speculative = slices.Sorted(maps.Keys(data.speculative))
		view.Speculative = slices.DeleteFunc(view.Speculative, func(address uint16) bool {
			return data.entries.Contains(address) || data.calls.Contains(address)
		})
		view.Known = data.known.Size()
		view.Modes = set.SortedFunc(data.modes, CompareSnapshots)
		views = append(views, view)
	}

	slices.SortFunc(views, func(a, b View) int {
		return cmp.Or(cmp.Compare(a.Bank, b.Bank), cmp.Compare(a.Origin, b.Origin))
	})

	return views
}

// NewView returns an analysis mapper that maps the windows of the mapping.
// The state supplies the register latches, for example to identify mapper
// registers.
func (m *Mapper) NewView(state Snapshot, mapping Mapping) *Mapper {
	next := m.NewTrace(state)
	if m.layout != nil {
		next.state = state
		next.selectMapping(mapping)
	}

	return next
}

// UnknownModes returns the registers of the state that select a mode and have
// no known value. A mode register only selects windows, and a called function
// does not inherit it.
func (m *Mapper) UnknownModes(state Snapshot) uint8 {
	return state.unknown & m.modeRegisters()
}

// GuessedModes returns the registers of the state that select a mode and have
// a guessed value. The program did not write the value.
func (m *Mapper) GuessedModes(state Snapshot) uint8 {
	return state.guessed & m.modeRegisters()
}

// GuessModes returns the state with guessed values in its known mode
// registers. Code in a guessed bank can be data, and its writes are guesses.
func (m *Mapper) GuessModes(state Snapshot) Snapshot {
	state.guessed |= m.modeRegisters() &^ state.unknown
	return state
}

// Modes returns the values of the mode registers of the state. The other
// registers are unknown.
func (m *Mapper) Modes(state Snapshot) Snapshot {
	modes := Snapshot{}
	if m.layout == nil {
		return modes
	}
	mask := m.layout.BankRegisters() &^ m.layout.InheritRegisters()
	for register := range len(state.registers) {
		if mask&(1<<register) == 0 || !state.known(register) {
			modes = modes.withUnknown(register)
		} else {
			modes = modes.with(register, state.registers[register])
		}
	}

	return modes
}

// WithModes returns the state with the known mode registers of modes in place
// of its unknown mode registers.
func (m *Mapper) WithModes(state, modes Snapshot) Snapshot {
	for register := range len(state.registers) {
		bit := uint8(1) << register
		if m.UnknownModes(state)&bit != 0 && modes.known(register) {
			state = state.with(register, modes.registers[register])
		}
	}

	return state
}

// MappingState returns a state that maps the PRG windows of the mapping, for
// example a mapping that an emulator reports. The search starts from the
// power-on state with unknown bank registers. Registers that the windows do
// not select keep their power-on value. The boolean is false if the model has
// no such state.
func (m *Mapper) MappingState(mapping Mapping) (Snapshot, bool) {
	if m.layout == nil {
		return Snapshot{}, false
	}
	state := m.PowerOn()
	for register := range len(state.registers) {
		if m.layout.BankRegisters()&(1<<register) != 0 {
			state = state.withUnknown(register)
		}
	}

	return m.searchMapping(state, mapping)
}

// EntryState returns a state for a resolved static entry without a caller.
// It keeps bound values only for registers that select the entry's ROM window.
// Other bound values belong to callers of the view, not to this new entry.
func (m *Mapper) EntryState(state Snapshot, address uint16) Snapshot {
	if m.layout == nil {
		return state
	}
	discard := state.bound &^ m.layout.ReadRegisters(state, address)
	for register := range len(state.registers) {
		if discard&(1<<register) != 0 {
			state = state.withUnknown(register)
		}
	}

	return state
}

// ResolveROM returns the states that map the ROM offset at the address. If
// the state has unknown registers that select the window of the address, only
// the values that map the ROM offset are part of the result.
func (m *Mapper) ResolveROM(state Snapshot, address uint16, physical int) []Snapshot {
	var states []Snapshot
	for _, candidate := range m.ResolveState(state, address) {
		if offset, ok := m.Mapping(candidate).Physical(address); ok && offset == physical {
			states = append(states, candidate)
		}
	}

	return states
}

// WithoutInherited returns the state with unknown values in place of the
// registers that hold the value of the caller of a function.
func (s Snapshot) WithoutInherited() Snapshot {
	for register := range len(s.registers) {
		if s.inherited&(1<<register) != 0 {
			s = s.withUnknown(register)
		}
	}

	return s
}

// WithoutGuesses returns the state with unknown values in place of the
// guessed registers.
func (s Snapshot) WithoutGuesses() Snapshot {
	for register := range len(s.registers) {
		if s.guessed&(1<<register) != 0 {
			s = s.withUnknown(register)
		}
	}

	return s
}

// share returns the state with the registers that have the same known value
// in both states. Other registers are unknown.
func (s Snapshot) share(other Snapshot) Snapshot {
	for register := range len(s.registers) {
		if !s.known(register) {
			continue
		}
		if !other.known(register) || s.registers[register] != other.registers[register] {
			s = s.withUnknown(register)
		}
	}

	return s
}

// add adds an instruction address in a state to its view.
func (b *ViewBuilder) add(state Snapshot, address uint16, kind LocationKind) {
	key, mapping, ok := b.viewKey(state, address)
	if !ok {
		return
	}
	shared := state.WithoutInherited()
	open := b.openWindows(state, mapping)

	data, ok := b.views[key]
	if !ok {
		data = &viewData{
			view: View{
				Bank:    key.Bank,
				Origin:  key.Origin,
				Mapping: mapping,
				State:   shared,
			},
			open:             open,
			handlers:         set.New[uint16](),
			entries:          set.New[uint16](),
			calls:            set.New[uint16](),
			hints:            set.New[uint16](),
			code:             set.New[uint16](),
			instructions:     set.New[uint16](),
			known:            set.New[uint16](),
			modes:            set.New[Snapshot](),
			speculative:      set.New[uint16](),
			speculativeCalls: set.New[uint16](),
		}
		b.views[key] = data
	} else {
		data.addMapping(mapping, open)
		data.view.State = data.view.State.share(shared)
	}

	_, known := b.mem.ReadSnapshot(state.WithoutGuesses(), address)
	known = known && kind != SpeculativeCodeLocation && kind != SpeculativeLocation && kind != SpeculativeCallLocation
	if known {
		data.known.Add(address)
	}

	if b.mem.UnknownModes(state) == 0 && b.mem.GuessedModes(state) == 0 {
		data.modes.Add(b.mem.Modes(state))
	}

	data.addLocation(address, kind, known)
	data.code.Add(address)
	if kind == CodeLocation || kind == SpeculativeCodeLocation {
		data.instructions.Add(address)
	}
}

// viewKey returns the view of an address in a state and the mapping of the
// state. The result is false if the state does not map the address.
func (b *ViewBuilder) viewKey(state Snapshot, address uint16) (ViewKey, Mapping, bool) {
	mapping := b.Mapping(state)
	physical, ok := mapping.Physical(address)
	if !ok {
		return ViewKey{}, mapping, false
	}

	bnk := b.mem.banks[physical/b.mem.layout.BankSize()]
	key := ViewKey{
		Bank:   bnk.id,
		Origin: address - uint16(physical-bnk.romOffset),
	}

	return key, mapping, true
}

// addHints adds the hints after all other locations. A hint in a view of
// other locations does not change the mapping of the view, so that the
// analysis keeps the windows that the other locations map. Other hints
// create their own views.
func (b *ViewBuilder) addHints() {
	explored := set.New[ViewKey]()
	for key := range b.views {
		explored.Add(key)
	}

	for _, hint := range b.hints {
		key, _, ok := b.viewKey(hint.State, hint.Address)
		if !ok {
			continue
		}
		if explored.Contains(key) {
			data := b.views[key]
			data.hints.Add(hint.Address)
			data.code.Add(hint.Address)

			continue
		}
		b.add(hint.State, hint.Address, HintLocation)
	}

	b.hints = nil
}

// openWindows returns the windows that the state does not map because the
// callers supply their banks.
func (b *ViewBuilder) openWindows(state Snapshot, mapping Mapping) uint8 {
	if state.inherited == 0 {
		return 0
	}
	var open uint8
	for window := range mapping {
		if mapping[window] < 0 && b.mem.Depends(state, uint16(window*0x2000)) != 0 {
			open |= 1 << window
		}
	}

	return open
}

// modeRegisters returns the registers that select a mode.
func (m *Mapper) modeRegisters() uint8 {
	if m.layout == nil {
		return 0
	}
	return m.layout.BankRegisters() &^ m.layout.InheritRegisters()
}

// searchMapping resolves the first window that the state does not map like
// the mapping. A candidate can change windows that the state already maps,
// so each step checks all windows again.
func (m *Mapper) searchMapping(state Snapshot, mapping Mapping) (Snapshot, bool) {
	current := m.Mapping(state)
	window := prgStartAddress / 0x2000
	for window < len(mapping) && (mapping[window] < 0 || current[window] == mapping[window]) {
		window++
	}

	if window == len(mapping) {
		return state, true
	}
	for _, candidate := range m.ResolveROM(state, uint16(window*0x2000), mapping[window]) {
		if found, ok := m.searchMapping(candidate, mapping); ok {
			return found, true
		}
	}

	return Snapshot{}, false
}

func (data *viewData) addLocation(address uint16, kind LocationKind, known bool) {
	switch kind {
	case HandlerLocation:
		if known {
			data.handlers.Add(address)
			data.entries.Add(address)
		} else {
			data.speculative.Add(address)
		}

	case SpeculativeLocation:
		data.speculative.Add(address)

	case SpeculativeCallLocation:
		data.speculative.Add(address)
		data.speculativeCalls.Add(address)

	case EntryLocation:
		if known {
			data.entries.Add(address)
		} else {
			data.speculative.Add(address)
		}

	case CallLocation:
		if known {
			data.calls.Add(address)
		} else {
			data.speculative.Add(address)
			data.speculativeCalls.Add(address)
		}

	case HintLocation:
		data.hints.Add(address)
	}
}

// addMapping adds the mapping of a state to the view. A window that the
// callers supply in the state does not change the view. The first state
// that maps an open window of the view sets its bank.
func (data *viewData) addMapping(mapping Mapping, open uint8) {
	for window := range mapping {
		bit := uint8(1) << window
		switch {
		case open&bit != 0:
			// The callers of the state supply the bank.

		case data.open&bit != 0:
			data.view.Mapping[window] = mapping[window]
			data.open &^= bit

		case data.view.Mapping[window] != mapping[window]:
			data.view.Mapping[window] = -1
		}
	}
}
