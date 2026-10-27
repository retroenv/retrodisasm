package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

func (ex *mappingExplorer) plausibleProbeInstruction(state mapper.Snapshot, pc uint16, ins flowInstruction,
	seen set.Set[uint16], unchanged bool) bool {

	return plausibleMappedInstruction(ex.mem, ins) && (!unchanged || !ex.probeOverlapsCode(state, pc, ins.size, seen))
}

// probeOverlapsCode rejects conflicting instruction boundaries in a bank
// probe. A branch can reveal that the guessed entry was an operand.
// Explicit code evidence can confirm both overlapping starts.
func (ex *mappingExplorer) probeOverlapsCode(state mapper.Snapshot, pc uint16, size int, seen set.Set[uint16]) bool {
	for distance := uint16(1); distance < uint16(size); distance++ {
		next := pc + distance
		if seen.Contains(next) && !ex.provenProbeOverlap(state, pc, next) {
			return true
		}
	}

	for distance := uint16(1); distance < cpu6502.MaxOpcodeSize && distance <= pc; distance++ {
		previous := pc - distance
		if !seen.Contains(previous) {
			continue
		}
		owner, known := readFlowInstruction(ex.mem, state, previous)
		if known && owner.size > int(distance) && !ex.provenProbeOverlap(state, pc, previous) {
			return true
		}
	}

	return false
}

func (ex *mappingExplorer) provenProbeOverlap(state mapper.Snapshot, first, second uint16) bool {
	mapping := ex.views.Mapping(state)
	firstPhysical := physicalOffset(mapping, first)
	secondPhysical := physicalOffset(mapping, second)

	return ex.isCodeCandidate(ex.codeHint(first), firstPhysical) &&
		ex.isCodeCandidate(ex.codeHint(second), secondPhysical)
}
