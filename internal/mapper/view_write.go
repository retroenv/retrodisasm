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
