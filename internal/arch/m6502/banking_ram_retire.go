package m6502

import (
	"slices"
	"unique"

	"github.com/retroenv/retrogolib/set"
)

// functionCallers returns each current caller once, in discovery order.
// A caller can occur in several replaced analyses of the same function.
func (ex *mappingExplorer) functionCallers(entry uint16) []returnSite {
	seen := set.New[returnSite]()
	var sites []returnSite
	for _, site := range ex.retiredCallers[entry] {
		if ex.currentInputs(site.context) && !seen.Contains(site) {
			seen.Add(site)
			sites = append(sites, site)
		}
	}

	for _, id := range ex.functions[entry] {
		for _, site := range ex.summaries[id].callers {
			if !ex.currentInputs(site.context) || seen.Contains(site) {
				continue
			}
			seen.Add(site)
			sites = append(sites, site)
		}
	}

	return sites
}

// retireAnalyses releases states whose function inputs have changed.
// Their code addresses remain available for output and entry checks.
func (ex *mappingExplorer) retireAnalyses() {
	ex.retireRAMFlows()
	for loc := range ex.seen {
		if ex.currentInputs(loc.context) {
			continue
		}
		if ex.publishCode(loc) {
			ex.retiredCode.Add(callEntry{
				state:       loc.state,
				pc:          loc.pc,
				speculative: loc.speculative,
			})
		}

		delete(ex.seen, loc)
	}

	ex.retireCallers()
	for key, id := range ex.contexts {
		if !ex.currentInputs(id) {
			delete(ex.contexts, key)
		}
	}

	for context, summary := range ex.summaries {
		if !ex.currentInputs(context) {
			summary.demands = nil
			summary.demandSet = nil
			summary.bankRequests = nil

			continue
		}
		ex.retireCallerSites(summary)
		// A caller can be iterating over the old list during this cleanup.
		summary.demands = slices.DeleteFunc(slices.Clone(summary.demands), func(id demandID) bool {
			if ex.currentInputs(ex.demandValues[id].location.context) {
				return false
			}
			delete(summary.demandSet, id)
			return true
		})
	}

	ex.retireCaches()
}

// retireCallerSites releases obsolete callers of a current function analysis.
// Keep old slices intact because a nested call can still be reading them.
func (ex *mappingExplorer) retireCallerSites(summary *callSummary) {
	if slices.ContainsFunc(summary.callers, func(site returnSite) bool {
		return !ex.currentInputs(site.context)
	}) {

		summary.callers = slices.DeleteFunc(slices.Clone(summary.callers), func(site returnSite) bool {
			if ex.currentInputs(site.context) {
				return false
			}
			delete(summary.callerSet, site)
			return true
		})
	}

	if slices.ContainsFunc(summary.bankCallers, func(site bankCaller) bool {
		return !ex.currentInputs(site.context)
	}) {

		summary.bankCallers = slices.DeleteFunc(slices.Clone(summary.bankCallers), func(site bankCaller) bool {
			if ex.currentInputs(site.context) {
				return false
			}
			delete(summary.bankCallerSet, site)
			return true
		})
	}
}

// retireCaches releases values that only obsolete analyses can use. Demand
// IDs and source contexts stay valid for callers that still read an old list.
func (ex *mappingExplorer) retireCaches() {
	ex.retireLoopPaths()
	for key := range ex.widened {
		if !ex.currentInputs(key.context) {
			delete(ex.widened, key)
		}
	}

	for key := range ex.stateCounts {
		if !ex.currentInputs(key.context) {
			delete(ex.stateCounts, key)
		}
	}

	for d, id := range ex.demandIDs {
		if !ex.currentInputs(d.location.context) {
			delete(ex.demandIDs, d)
			ex.demandValues[id].values = unique.Handle[registers]{}
		}
	}

	for key := range ex.ramVariants {
		entry := key.entry.pc
		ram := ex.ramNeeds[ex.functionRAMKey(key.entry.state, entry)]
		if key.inputs != ex.needs[entry] || key.registers.ram.supplied != ram {
			delete(ex.ramVariants, key)
		}
	}

	for key := range ex.cpuVariants {
		entry := key.entry.pc
		ram := ex.ramNeeds[ex.functionRAMKey(key.entry.state, entry)]
		if key.inputs != ex.needs[entry] || key.registers.ram.supplied != ram {
			delete(ex.cpuVariants, key)
		}
	}
}

// retireCallers keeps callers needed by later input requests. The old
// function bodies cannot run again, so their exits and caller sets are removed.
func (ex *mappingExplorer) retireCallers() {
	for entry, ids := range ex.functions {
		seen := set.New[returnSite]()
		var sites []returnSite
		for _, site := range ex.retiredCallers[entry] {
			if ex.currentInputs(site.context) && !seen.Contains(site) {
				seen.Add(site)
				sites = append(sites, site)
			}
		}

		for _, id := range ids {
			if ex.currentInputs(id) {
				continue
			}
			summary := ex.summaries[id]
			for _, site := range summary.callers {
				if ex.currentInputs(site.context) && !seen.Contains(site) {
					seen.Add(site)
					sites = append(sites, site)
				}
			}

			summary.callers = nil
			summary.callerSet = nil
			summary.bankCallers = nil
			summary.bankCallerSet = nil
			summary.exits = nil
			summary.exitOrder = nil
		}

		ex.retiredCallers[entry] = sites
	}
}

func (ex *mappingExplorer) exploredCode() set.Set[callEntry] {
	code := set.New[callEntry]()
	for entry := range ex.retiredCode {
		code.Add(entry)
	}

	for loc := range ex.seen {
		if !ex.publishCode(loc) {
			continue
		}
		code.Add(callEntry{
			state:       loc.state,
			pc:          loc.pc,
			speculative: loc.speculative,
		})
	}

	return code
}

// publishCode excludes queue locations where instruction decoding must stop.
func (ex *mappingExplorer) publishCode(loc flowLocation) bool {
	ins, ok := readFlowInstruction(ex.mem, loc.state, loc.pc)
	if !ok {
		return false
	}
	return ex.allowedInstruction(loc, ins)
}

// allowedInstruction applies the same code checks to execution and output.
func (ex *mappingExplorer) allowedInstruction(loc flowLocation, ins flowInstruction) bool {
	if loc.branch && !ex.allowedTransferTarget(loc.state, loc.pc, ex.speculativeCode(loc)) {
		return false
	}
	return !ex.stopAtUnofficial || !stopAtUnofficialInstruction(ins.op.Instruction, loc.branch, ex.codeHint(loc.pc))
}
