package mapper

// HasLatchReads reports whether CPU reads can write a PRG bank latch.
func (m *Mapper) HasLatchReads() bool {
	_, ok := m.layout.(bankLatchReader)
	return ok
}

// ReadBankLatch returns the state after a possible control read. Mask bits
// identify known address bits. Unknown address bits can select any value.
// The returned flag reports a possible control read, even if the state is equal.
func (m *Mapper) ReadBankLatch(state Snapshot, address, mask uint16) (Snapshot, bool) {
	reader, ok := m.layout.(bankLatchReader)
	if !ok {
		return state, false
	}

	return reader.ReadBankLatch(state, address, mask)
}

type bankLatchReader interface {
	ReadBankLatch(state Snapshot, address, mask uint16) (Snapshot, bool)
}
