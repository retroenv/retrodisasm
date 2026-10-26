package m6502

import (
	"slices"

	"github.com/retroenv/retrogolib/set"
)

// SetRAMInterrupts registers pointer reads for confirmed RAM JMP trampolines.
// Targets from parsed assignments stay inferred and cannot split ordinary code.
func (ar *Arch6502) SetRAMInterrupts(entries []uint16) {
	for _, entry := range entries {
		low, lowRAM := ar.callbackRAMAddress(entry + 1)
		high, highRAM := ar.callbackRAMAddress(entry + 2)
		if !lowRAM || !highRAM || low == high {
			continue
		}
		pointer := callbackPointer{
			low:  low,
			high: high,
		}
		if ar.ramInterruptUses == nil {
			ar.ramInterruptUses = set.New[callbackPointer]()
		}

		ar.ramInterruptUses.Add(pointer)
		ar.useCallbackPointer(pointer)
	}
}

// RAMInterruptVectors returns the vectors that use this parsed assignment.
// The exploration must have confirmed a RAM JMP at each vector's entry.
func (ar *Arch6502) RAMInterruptVectors(address, from uint16) []uint16 {
	pointers := ar.callbackSources[callbackTarget{
		address: address,
		from:    from,
	}]
	if len(pointers) == 0 || len(ar.ramInterruptUses) == 0 {
		return nil
	}
	var vectors []uint16
	for _, vector := range interruptVectors {
		entry, err := ar.dis.ReadMemoryWord(vector)
		if err != nil {
			continue
		}
		low, lowRAM := ar.callbackRAMAddress(entry + 1)
		high, highRAM := ar.callbackRAMAddress(entry + 2)
		pointer := callbackPointer{
			low:  low,
			high: high,
		}
		if lowRAM && highRAM && ar.ramInterruptUses.Contains(pointer) &&
			!ar.callbackData.Contains(pointer) && slices.Contains(pointers, pointer) {

			vectors = append(vectors, vector)
		}
	}

	return vectors
}
