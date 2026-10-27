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
	sites := ex.appendCurrentCallers(nil, seen, ex.retiredCallers[entry])
	for _, id := range ex.functions[entry] {
		sites = ex.appendCurrentCallers(sites, seen, ex.summaries[id].callers)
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
		summary.demands = retireObsolete(summary.demands, summary.demandSet, func(id demandID) bool {
			return !ex.currentInputs(ex.demandValues[id].location.context)
		})
	}

	ex.retireCaches()
}

// retireCallerSites releases obsolete callers of a current function analysis.
// Keep old slices intact because a nested call can still be reading them.
func (ex *mappingExplorer) retireCallerSites(summary *callSummary) {
	summary.callers = retireObsolete(summary.callers, summary.callerSet, func(site returnSite) bool {
		return !ex.currentInputs(site.context)
	})
	summary.bankCallers = retireObsolete(summary.bankCallers, summary.bankCallerSet, func(site bankCaller) bool {
		return !ex.currentInputs(site.context)
	})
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
		if ex.staleVariant(key) {
			delete(ex.ramVariants, key)
		}
	}

	for key := range ex.cpuVariants {
		if ex.staleVariant(key) {
			delete(ex.cpuVariants, key)
		}
	}
}

// staleVariant reports whether the function inputs of a variant key have changed.
func (ex *mappingExplorer) staleVariant(key callKey) bool {
	entry := key.entry.pc
	ram := ex.ramNeeds[ex.functionRAMKey(key.entry.state, entry)]

	return key.inputs != ex.needs[entry] || key.registers.ram.supplied != ram
}

// retireCallers keeps callers needed by later input requests. The old
// function bodies cannot run again, so their exits and caller sets are removed.
func (ex *mappingExplorer) retireCallers() {
	for entry, ids := range ex.functions {
		seen := set.New[returnSite]()
		sites := ex.appendCurrentCallers(nil, seen, ex.retiredCallers[entry])
		for _, id := range ids {
			if ex.currentInputs(id) {
				continue
			}
			summary := ex.summaries[id]
			sites = ex.appendCurrentCallers(sites, seen, summary.callers)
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

// appendCurrentCallers appends each current caller that seen does not contain.
func (ex *mappingExplorer) appendCurrentCallers(sites []returnSite, seen set.Set[returnSite],
	callers []returnSite) []returnSite {

	for _, site := range callers {
		if ex.currentInputs(site.context) && !seen.Contains(site) {
			seen.Add(site)
			sites = append(sites, site)
		}
	}

	return sites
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

// retireObsolete removes obsolete items from a list and from its index set.
// It changes a copy, because a caller can still iterate over the old list.
func retireObsolete[T comparable](items []T, index set.Set[T], obsolete func(T) bool) []T {
	if !slices.ContainsFunc(items, obsolete) {
		return items
	}
	return slices.DeleteFunc(slices.Clone(items), func(item T) bool {
		if !obsolete(item) {
			return false
		}
		delete(index, item)
		return true
	})
}
