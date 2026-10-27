package mapper

// GuessedRAMModes returns the RAM controls that the program did not set.
func (m *Mapper) GuessedRAMModes(state Snapshot) uint8 {
	return state.guessed & m.ramModeRegisters(state)
}

// GuessRAMModes marks known RAM control values as guesses.
func (m *Mapper) GuessRAMModes(state Snapshot) Snapshot {
	state.guessed |= m.ramModeRegisters(state) &^ state.unknown
	return state
}

// RAMModes returns the controls that determine RAM permissions. Other
// registers are unknown. These controls do not select PRG ROM windows.
func (m *Mapper) RAMModes(state Snapshot) Snapshot {
	return state.keepRegisters(m.ramModeRegisters(state))
}

// UnknownRAMModes returns the unknown controls needed to determine RAM
// permissions. Unknown RAM controls must not block PRG ROM reads.
func (m *Mapper) UnknownRAMModes(state Snapshot) uint8 {
	return state.unknown & m.ramModeRegisters(state)
}

// WithRAMModes supplies observed values for unknown RAM controls. Known
// controls and PRG ROM mapping registers keep their values.
func (m *Mapper) WithRAMModes(state, modes Snapshot) Snapshot {
	return state.withKnownRegisters(m.UnknownRAMModes(state), modes)
}

func (m *Mapper) ramModeRegisters(state Snapshot) uint8 {
	if m.ramSize == 0 {
		return 0
	}
	switch model := m.layout.(type) {
	case mmc3:
		return 1 << mmc3RAM

	case mmc1:
		mask := uint8(1 << mmc1RAM)
		if !model.snrom || state.known(mmc1RAM) && state.registers[mmc1RAM] != 0 {
			return mask
		}
		mask |= 1<<mmc1CHRMode | 1<<mmc1RAMCHR0
		if !state.known(mmc1CHRMode) || state.registers[mmc1CHRMode] != 0 {
			mask |= 1 << mmc1RAMCHR1
		}

		return mask

	default:
		return 0
	}
}
