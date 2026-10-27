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
		pointer, ok := ar.ramInterruptPointer(program.Entry, program)
		if !ok {
			continue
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
			pointer, ok := ar.ramInterruptPointer(entry, program)
			if ok && !ar.callbackData.Contains(pointer) && slices.Contains(pointers, pointer) {
				origins = append(origins, mapper.RAMInterruptOrigin{
					Vector: vector,
					Prefix: program.Prefix,
				})
			}
		}
	}

	return origins
}

// ramInterruptPointer resolves the operand of the JMP after the RAM prefix
// of a program that starts at entry.
func (ar *Arch6502) ramInterruptPointer(entry uint16, program mapper.RAMInterruptProgram) (callbackPointer, bool) {
	jump := entry + uint16(len(program.Prefix))
	return ar.callbackRAMPointer(jump+1, jump+2)
}
