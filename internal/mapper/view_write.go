package mapper

// WriteSelectsOtherBank reports a definite change at the target in this view.
// Unknown mappings and boards with bus conflicts cannot establish this result.
func (m *Mapper) WriteSelectsOtherBank(address uint16, value byte, target uint16) bool {
	if m.layout == nil || m.layout.BusConflicts() != busConflictNone {
		return false
	}
	before, mapped := m.Resolve(target)
	if !mapped {
		return false
	}
	after, handled := m.Write(m.state, address, value)
	if !handled {
		return false
	}
	physical, known := m.Mapping(after).Physical(target)

	return known && physical != before
}

// WriteMaySelectOtherBank reports a possible change at the target in this view.
// Mask bits identify known value bits. Unknown mappings can change the bank.
func (m *Mapper) WriteMaySelectOtherBank(address uint16, value, mask byte, target uint16) bool {
	before, mapped := m.Resolve(target)
	if !mapped || !m.IsRegister(address) {
		return false
	}
	for candidate := range 256 {
		if byte(candidate)&mask != value&mask {
			continue
		}
		for state := range m.WriteCandidates(m.state, address, byte(candidate)) {
			physical, known := m.Mapping(state).Physical(target)
			if !known || physical != before {
				return true
			}
		}
	}

	return false
}
