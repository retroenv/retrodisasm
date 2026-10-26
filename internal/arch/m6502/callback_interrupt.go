package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/set"
)

// SetRAMInterrupts registers the JMP operands after each verified RAM prefix.
// Targets from parsed assignments stay inferred and cannot split ordinary code.
func (ar *Arch6502) SetRAMInterrupts(programs []mapper.RAMInterruptProgram) {
	for _, program := range programs {
		jump := program.Entry + uint16(len(program.Prefix))
		low, lowRAM := ar.callbackRAMAddress(jump + 1)
		high, highRAM := ar.callbackRAMAddress(jump + 2)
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

		if !slices.Contains(ar.ramPrograms, program) {
			ar.ramPrograms = append(ar.ramPrograms, program)
		}

		ar.ramInterruptUses.Add(pointer)
		ar.useCallbackPointer(pointer)
	}
}

// RAMInterruptOrigins returns the vectors and RAM prefixes that use this assignment.
func (ar *Arch6502) RAMInterruptOrigins(address, from uint16) []mapper.RAMInterruptOrigin {
	pointers := ar.callbackSources[callbackTarget{
		address: address,
		from:    from,
	}]
	if len(pointers) == 0 || len(ar.ramInterruptUses) == 0 {
		return nil
	}
	var origins []mapper.RAMInterruptOrigin
	for _, vector := range interruptVectors {
		entry, err := ar.dis.ReadMemoryWord(vector)
		if err != nil {
			continue
		}
		for _, program := range ar.ramPrograms {
			base, baseRAM := ar.callbackRAMAddress(program.Entry)
			physical, entryRAM := ar.callbackRAMAddress(entry)
			if !baseRAM || !entryRAM || base != physical {
				continue
			}
			jump := entry + uint16(len(program.Prefix))
			low, lowRAM := ar.callbackRAMAddress(jump + 1)
			high, highRAM := ar.callbackRAMAddress(jump + 2)
			pointer := callbackPointer{
				low:  low,
				high: high,
			}
			if lowRAM && highRAM && !ar.callbackData.Contains(pointer) && slices.Contains(pointers, pointer) {
				origins = append(origins, mapper.RAMInterruptOrigin{
					Vector: vector,
					Prefix: program.Prefix,
				})
			}
		}
	}

	return origins
}
