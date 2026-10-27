package m6502

import "github.com/retroenv/retrodisasm/internal/mapper"

// markUntakenBranch keeps a plausible forward target available to the decoder.
// The CPU analysis does not execute an edge whose condition is false.
func (ex *mappingExplorer) markUntakenBranch(loc, next flowLocation, ins flowInstruction) {
	target := next.pc + uint16(int16(int8(ins.operand)))
	if target <= next.pc || target/windowSize != loc.pc/windowSize || !ex.plausibleCode(loc.state, target) {
		return
	}
	loc.speculative = true
	ex.markFlow(loc, target, mapper.EntryLocation)
}
