package m6502

import (
	"unique"

	"github.com/retroenv/retrodisasm/internal/mapper"
)

// bankCaller identifies the values that a caller supplies to a bank request.
// Return addresses and CPU or RAM values do not change these bank values.
type bankCaller struct {
	context int
	state   mapper.Snapshot
}

// bankRequest identifies a bound request and the mapping merge that it uses.
// A new merge or call target can change which guessed entries must be marked.
type bankRequest struct {
	entry       callEntry
	path        branchPath
	widened     mapper.Snapshot
	missing     uint8
	hasWidened  bool
	branch      bool
	call        bool
	speculative bool
}

// bankRequestValues keeps the last snapshot and the join of all earlier requests.
type bankRequestValues struct {
	last      unique.Handle[registers]
	registers registers
}

// registerValues reads the snapshot that all forwarded copies of a demand share.
func (d demand) registerValues() registers {
	if d.values == (unique.Handle[registers]{}) {
		return registers{}
	}
	return d.values.Value()
}

func (ex *mappingExplorer) addBankCaller(context int, site returnSite) {
	caller := bankCaller{
		context: site.context,
		state:   site.state,
	}
	summary := ex.summaries[context]
	if summary.bankCallerSet.Contains(caller) {
		return
	}
	summary.bankCallerSet.Add(caller)
	summary.bankCallers = append(summary.bankCallers, caller)
	for _, id := range summary.demands {
		ex.serve(caller, ex.demandValues[id])
	}
}

func (ex *mappingExplorer) shareDemand(d demand) demandID {
	if id, exists := ex.demandIDs[d]; exists {
		return id
	}
	id := demandID(len(ex.demandValues))
	ex.demandIDs[d] = id
	ex.demandValues = append(ex.demandValues, d)

	return id
}

// repeatBankRequest reports whether earlier requests cover these registers.
// All requests with this key queue the same candidate banks. Their register
// joins already cover a later request that supplies no new information.
func (ex *mappingExplorer) repeatBankRequest(d demand, missing uint8) bool {
	loc := d.location
	widened, known := ex.widened[widenKey{
		context:     loc.context,
		pc:          loc.pc,
		path:        loc.path,
		speculative: loc.speculative,
	}]
	key := bankRequest{
		path: loc.path,
		entry: callEntry{
			state: loc.state,
			pc:    loc.pc,
		},
		widened:     widened,
		missing:     missing,
		hasWidened:  known,
		branch:      loc.branch,
		call:        ex.isCallEntry(loc),
		speculative: loc.speculative,
	}
	requests := ex.bankRequestCache(loc.context)
	previous := requests[key]
	if previous != nil && previous.last == d.values {
		return true
	}
	regs := d.registerValues()
	if previous != nil {
		previous.last = d.values
		regs = joinRegisters(previous.registers, regs)
		if regs == previous.registers {
			return true
		}
		previous.registers = regs
	} else {
		requests[key] = &bankRequestValues{
			last:      d.values,
			registers: regs,
		}
	}

	return false
}

// bankRequestCache keeps requests separate for each function analysis.
func (ex *mappingExplorer) bankRequestCache(context int) map[bankRequest]*bankRequestValues {
	requests := &ex.rootBankRequests
	if context != rootContext {
		requests = &ex.summaries[context].bankRequests
	}

	if *requests == nil {
		*requests = make(map[bankRequest]*bankRequestValues)
	}

	return *requests
}

func shareRegisters(regs registers) unique.Handle[registers] {
	if regs == (registers{}) {
		return unique.Handle[registers]{}
	}
	return unique.Make(regs)
}
