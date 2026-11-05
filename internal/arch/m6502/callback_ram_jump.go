package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
)

// recordRAMInterruptJump checks an immediate load and a store of the JMP
// opcode to the RAM entry of an interrupt vector. The interrupt then executes
// a JMP instruction in RAM, and the next two RAM bytes hold its target. The
// mapping exploration records this RAM program only if one path knows all
// three bytes. A program can store the opcode and the target in different
// code paths, for example the opcode at reset and the target before it
// enables the interrupt. The store must be explored code in a bank view.
func (ar *Arch6502) recordRAMInterruptJump(address uint16, store *offset.DisasmOffset) {
	_, code, ok := ar.precedingInstructions(address, store.Context, []int{2},
		sequenceSameContext|sequenceNoCodeAsData|sequenceNoEntry)
	if !ok {
		return
	}
	destination, value, rest, ok := literalStore(append(code, store.Data...))
	if !ok || len(rest) != 0 || value != opcodeJmpAbsolute {
		return
	}
	if ar.exploredEntries {
		checker, known := ar.dis.(codeEvidence)
		if !known || !checker.IsExploredOpcode(address) {
			return
		}
	}

	stub, ok := ar.callbackRAMAddress(destination)
	if !ok {
		return
	}

	for _, vector := range interruptVectors {
		entry, err := ar.dis.ReadMemoryWord(vector)
		if err != nil {
			continue
		}
		if physical, ram := ar.callbackRAMAddress(entry); ram && physical == stub {
			ar.SetRAMInterrupts([]mapper.RAMInterruptProgram{{
				Entry: entry,
			}})
		}
	}
}
