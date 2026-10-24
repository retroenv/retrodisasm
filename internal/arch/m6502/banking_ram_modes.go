package m6502

import "github.com/retroenv/retrodisasm/internal/mapper"

// deferRAMModes keeps the original root and also permits observed RAM
// control states. It does not postpone a reset or assume that RAM is enabled.
func (ex *mappingExplorer) deferRAMModes(work flowWork) {
	if ex.mem.UnknownRAMModes(work.location.state) == 0 {
		return
	}
	ex.ramDeferred = append(ex.ramDeferred, work)
	for _, modes := range ex.ramModes {
		ex.enqueueRAMModes(work, modes)
	}
}

func (ex *mappingExplorer) observeRAMModes(state mapper.Snapshot) {
	modes := ex.mem.RAMModes(state)
	if ex.mem.UnknownRAMModes(modes) != 0 || ex.mem.GuessedRAMModes(state) != 0 || ex.ramModeSet.Contains(modes) {
		return
	}
	ex.ramModeSet.Add(modes)
	ex.ramModes = append(ex.ramModes, modes)
	for _, work := range ex.ramDeferred {
		ex.enqueueRAMModes(work, modes)
	}
}

func (ex *mappingExplorer) enqueueRAMModes(work flowWork, modes mapper.Snapshot) {
	next := work.location
	next.state = ex.mem.WithRAMModes(next.state, modes)
	if next.state == work.location.state {
		return
	}
	kind := mapper.EntryLocation
	if ex.isCallEntry(next) {
		kind = mapper.CallLocation
	}

	ex.markFlow(next, next.pc, kind)
	ex.enqueue(next, work.registers)
}
