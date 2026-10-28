package m6502

import "github.com/retroenv/retrogolib/set"

// recordIndirectTarget keeps a resolved target separate from bank guesses.
// Its source can remain speculative. A guessed destination bank is rejected.
func (ex *mappingExplorer) recordIndirectTarget(loc flowLocation, target uint16) {
	if _, known := ex.mem.ReadSnapshot(loc.state.WithoutGuesses(), target); !known {
		return
	}
	if !ex.allowedTransferTarget(loc.state, target, loc.speculative) {
		return
	}
	if ex.indirectTargets == nil {
		ex.indirectTargets = set.New[callEntry]()
	}

	ex.indirectTargets.Add(callEntry{
		state: loc.state,
		pc:    target,
	})
}
