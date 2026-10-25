package m6502

import (
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const minErasedTail = 0x100

// AllowSpeculativeTableEntry requires code evidence when a guessed table
// points into an erased ROM tail. Other table entries keep their normal rules.
func (ar *Arch6502) AllowSpeculativeTableEntry(address uint16) bool {
	if ar.mapper.ReadMemory(address) != 0xff || !ar.looksErasedTail(address) {
		return true
	}
	if ar.mapper.OffsetInfo(address).CodeHint == program.CodeOffset {
		return true
	}
	checker, known := ar.dis.(codeEvidence)

	return known && (checker.IsExecutedOpcode(address) || checker.IsExploredOpcode(address))
}

// looksErasedTail reports a uniform $FF tail of at least one CPU page.
// The scan stops at a CPU window boundary or the interrupt vectors.
func (ar *Arch6502) looksErasedTail(address uint16) bool {
	if address < prgStartAddress || address >= cpu6502.InterruptVectorStartAddress {
		return false
	}
	start := uint32(address)
	end := min((start/windowSize+1)*windowSize, uint32(cpu6502.InterruptVectorStartAddress))
	if end-start < minErasedTail {
		return false
	}
	for current := start; current < end; current++ {
		if ar.mapper.ReadMemory(uint16(current)) != 0xff {
			return false
		}
	}

	return true
}
