package m6502

// SetRAMInterrupts registers pointer reads for confirmed RAM JMP trampolines.
// Targets from parsed assignments stay inferred and cannot split ordinary code.
func (ar *Arch6502) SetRAMInterrupts(entries []uint16) {
	for _, entry := range entries {
		low, lowRAM := ar.callbackRAMAddress(entry + 1)
		high, highRAM := ar.callbackRAMAddress(entry + 2)
		if !lowRAM || !highRAM || low == high {
			continue
		}
		ar.useCallbackPointer(callbackPointer{
			low:  low,
			high: high,
		})
	}
}
