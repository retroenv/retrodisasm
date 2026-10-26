package m6502

import "github.com/retroenv/retrodisasm/internal/mapper"

// splitDispatchStates resolves unknown table banks without changing the
// dispatcher instructions. Guessed banks stay bound to the caller.
func (ex *mappingExplorer) splitDispatchStates(loc flowLocation, table splitDispatch) []mapper.Snapshot {
	states := []mapper.Snapshot{loc.state}
	if loc.speculative {
		return states
	}
	for _, address := range []uint16{table.table.low, table.table.high} {
		var candidates []mapper.Snapshot
		for _, state := range states {
			if _, mapped := ex.mem.ReadSnapshot(state, address); mapped {
				candidates = append(candidates, state)
				continue
			}
			for _, candidate := range ex.mem.ResolveBound(state, address, 0xff) {
				if ex.sameSplitInstructions(loc, table, candidate) {
					candidates = append(candidates, candidate)
				}
			}
		}

		states = candidates
	}

	return states
}

func (ex *mappingExplorer) sameSplitInstructions(loc flowLocation, table splitDispatch, state mapper.Snapshot) bool {
	original := ex.views.Mapping(loc.state)
	candidate := ex.views.Mapping(state)
	for address := table.start; address < loc.pc+3; address++ {
		before, beforeOK := original.Physical(address)
		after, afterOK := candidate.Physical(address)
		if !beforeOK || !afterOK || before != after {
			return false
		}
	}

	return true
}

func (ex *mappingExplorer) followSplitBank(loc, next flowLocation, regs registers, jump flowInstruction,
	table splitDispatch, index knownByte, guessed bool) {

	if guessed && index.known() {
		next.speculative = loc.speculative
		ex.followKnownSplitIndex(loc, next, regs, jump, table, index.value)
		return
	}
	if table.interleaved {
		ex.followInterleavedDispatch(loc, next, regs, jump, table, index)
		return
	}
	entries := ex.splitDispatchEntries(loc.state, table.table)
	loc.speculative = loc.speculative || !splitDispatchIndexBounded(index, len(entries))
	next.speculative = loc.speculative
	for i, entry := range entries {
		if byte(i)&index.mask != index.value || guessed && !ex.plausibleCode(loc.state, entry.target) {
			continue
		}
		values := table.registers(regs, byte(i), entry)
		ex.followJumpTarget(loc, next, values, jump, entry.target)
	}
}

func (ex *mappingExplorer) followKnownSplitIndex(loc, next flowLocation, regs registers, jump flowInstruction,
	table splitDispatch, index byte) {

	low, lowOK := ex.mem.ReadSnapshot(loc.state, table.table.low+uint16(index))
	high, highOK := ex.mem.ReadSnapshot(loc.state, table.table.high+uint16(index))
	target := uint16(low) | uint16(high)<<8
	if !lowOK || !highOK || !ex.isExecutable(target) || !ex.plausibleCode(loc.state, target) {
		return
	}
	entry := splitDispatchEntry{
		target: target,
		low:    low,
		high:   high,
	}
	values := table.registers(regs, index, entry)
	ex.followJumpTarget(loc, next, values, jump, target)
}
