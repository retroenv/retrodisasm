package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

// markKnownDispatchEntries keeps other table functions available to the decoder.
// A known index selects one execution path. Other entries have no CPU or RAM effects.
func (ex *mappingExplorer) markKnownDispatchEntries(loc flowLocation, regs registers, jump flowInstruction) {
	if loc.speculative || jump.op.Addressing != cpu6502.IndirectAddressing {
		return
	}
	key := callEntry{
		state: loc.state,
		pc:    loc.pc,
	}
	if ex.markedDispatches.Contains(key) {
		return
	}
	table, found := ex.splitDispatchSource(loc, jump.operand)
	if !found || !table.interleaved || !regs.ram.written.contains(table.lowRAM) || !regs.ram.written.contains(table.highRAM) {
		return
	}
	index := ex.splitDispatchIndex(loc, table, regs)
	if !index.known() || index.value&1 != 0 {
		return
	}
	if ex.markedDispatches == nil {
		ex.markedDispatches = set.New[callEntry]()
	}

	ex.markedDispatches.Add(key)
	loc.speculative = true
	for offset, entry := range ex.interleavedDispatchEntries(loc, table) {
		if offset != index.value && ex.plausibleCode(loc.state, entry.target) {
			ex.markFlow(loc, entry.target, mapper.EntryLocation)
		}
	}
}
