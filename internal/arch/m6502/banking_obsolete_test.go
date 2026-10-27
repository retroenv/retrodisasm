package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestObsoleteRAMAnalysisStopsBeforeBankResolution(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	ex.step(flowWork{location: flowLocation{
		context: 0,
		state:   ex.mem.Inherit(ex.mem.PowerOn(), 0),
		pc:      0x8000,
	}})
	assert.Empty(t, ex.demandValues)
	assert.Empty(t, ex.pending)
}

func TestNewInputRetiresOldFunctionAnalysis(t *testing.T) {
	for _, input := range []string{"CPU", "RAM"} {
		t.Run(input, func(t *testing.T) {
			ex := obsoleteRAMExplorer(t)
			site := returnSite{
				context: rootContext,
				state:   ex.mem.PowerOn(),
				pc:      0xe210,
				registers: registers{
					x: fullyKnown(2),
				},
			}
			ex.callFrom(0xe300, site)
			old := ex.functions[0xe300][0]
			for range 2 {
				if input == "CPU" {
					ex.depend(old, cpuDependency(entryX))
				} else {
					ex.dependRAM(old, ramInputs{zero: [4]uint64{1}})
				}
			}
			assert.Len(t, ex.functions[0xe300], 2)
			current := ex.functions[0xe300][1]
			assert.False(t, ex.currentInputs(old))
			assert.True(t, ex.currentInputs(current))
			assert.True(t, ex.currentInputs(1))
			assert.True(t, ex.currentInputs(rootContext))
			before := ex.exploredCode()
			ex.retireAnalyses()
			assert.Equal(t, before, ex.exploredCode())
			assert.Empty(t, ex.summaries[old].callers)
			assert.Equal(t, []returnSite{site}, ex.functionCallers(0xe300))
		})
	}
}

func TestObsoleteRAMAnalysisDoesNotPropagate(t *testing.T) {
	for _, action := range []string{"call", "source demand", "caller demand", "serve", "serve source", "return", "enqueue"} {
		t.Run(action, func(t *testing.T) {
			ex := obsoleteRAMExplorer(t)
			site := returnSite{
				context: 0,
				state:   ex.mem.PowerOn(),
				pc:      0xe000,
			}
			d := demand{location: flowLocation{
				context: 1,
				state:   site.state,
				pc:      site.pc,
			}}
			switch action {
			case "call":
				ex.callFrom(0xe200, site)

			case "source demand":
				d.location.context = 0
				ex.addDemand(1, d)

			case "caller demand":
				ex.addDemand(0, d)

			case "serve":
				ex.serve(bankCaller{
					context: site.context,
					state:   site.state,
				}, d)

			case "serve source":
				site.context = rootContext
				d.location.context = 0
				ex.serve(bankCaller{
					context: site.context,
					state:   site.state,
				}, d)

			case "return":
				ex.returnTo(site, functionExit{state: site.state}, registers{})

			case "enqueue":
				ex.enqueueResolved(flowLocation{
					context: 0,
					state:   site.state,
					pc:      site.pc,
				}, registers{})
			}
			assert.Empty(t, ex.contexts)
			assert.Empty(t, ex.demandValues)
			assert.Empty(t, ex.pending)
			assert.Empty(t, ex.marks)
		})
	}
}

func TestRetiredRAMAnalysisKeepsCode(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	state := ex.mem.PowerOn()
	oldState, handled := ex.mem.Write(state, 0xa000, 2)
	assert.True(t, handled)
	old := flowLocation{
		context: 0,
		state:   oldState,
		pc:      0xe100,
	}
	current := flowLocation{
		context: 1,
		state:   state,
		pc:      0xe200,
	}
	root := flowLocation{
		context: rootContext,
		state:   state,
		pc:      0xe000,
	}
	ex.seen[old] = registers{}
	ex.seen[current] = registers{}
	ex.seen[root] = registers{}
	before := ex.exploredCode()
	ex.retireAnalyses()
	assert.Len(t, ex.seen, 2)
	_, kept := ex.seen[current]
	assert.True(t, kept)
	_, kept = ex.seen[root]
	assert.True(t, kept)
	assert.Equal(t, before, ex.exploredCode())
	assert.Empty(t, ex.unexplored([]mapper.Entry{{State: oldState, Address: old.pc}}))
	assert.True(t, slices.Contains(slices.Collect(ex.states()), oldState))
	found := false
	for _, view := range ex.results().Views {
		found = found || slices.Contains(view.Code, old.pc)
	}
	assert.True(t, found)
	ex.retireAnalyses()
	assert.Len(t, ex.retiredCode, 1)
}

func TestFunctionCallersKeepCurrentUniqueSites(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	root := returnSite{
		context: rootContext,
		pc:      0xe010,
	}
	current := returnSite{
		context: 1,
		pc:      0xe210,
	}
	stale := returnSite{
		context: 0,
		pc:      0xe110,
	}
	ex.functions[0xe200] = []int{0, 1}
	ex.summaries[0].callers = []returnSite{root, stale}
	ex.summaries[1].callers = []returnSite{root, current}
	assert.Equal(t, []returnSite{root, current}, ex.functionCallers(0xe200))
	ex.retireAnalyses()
	assert.Empty(t, ex.summaries[0].callers)
	assert.Equal(t, []returnSite{root}, ex.retiredCallers[0xe200])
	assert.Equal(t, []returnSite{root, current}, ex.functionCallers(0xe200))
}

func TestRetiredRAMAnalysisDropsObsoleteDemands(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	old := demand{location: flowLocation{
		context: 0,
		pc:      0xe100,
	}}
	current := demand{location: flowLocation{
		context: 1,
		pc:      0xe200,
	}}
	oldID := ex.shareDemand(old)
	currentID := ex.shareDemand(current)
	ex.summaries[0].demands = []demandID{currentID}
	ex.summaries[0].demandSet.Add(currentID)
	ex.summaries[1].demands = []demandID{oldID, currentID}
	ex.summaries[1].demandSet.Add(oldID)
	ex.summaries[1].demandSet.Add(currentID)
	original := ex.summaries[1].demands
	oldKey := callKey{entry: callEntry{pc: 0xe100}}
	currentKey := callKey{entry: callEntry{pc: 0xe200}}
	ex.contexts[oldKey] = 0
	ex.contexts[currentKey] = 1
	ex.retireAnalyses()
	assert.Len(t, ex.contexts, 1)
	assert.Equal(t, 1, ex.contexts[currentKey])
	assert.Empty(t, ex.summaries[0].demands)
	assert.Empty(t, ex.summaries[0].demandSet)
	assert.Equal(t, []demandID{currentID}, ex.summaries[1].demands)
	assert.Len(t, ex.summaries[1].demandSet, 1)
	assert.True(t, ex.summaries[1].demandSet.Contains(currentID))
	assert.Equal(t, []demandID{oldID, currentID}, original)
}

func TestRetiredAnalysisDropsObsoleteCallers(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	summary := ex.summaries[1]
	summary.exits = make(map[functionExit]registers)
	for index, context := range []int{0, 1, rootContext} {
		var regs registers
		regs.ram.write(0xff, fullyKnown(byte(index+1)))
		summary.callers = append(summary.callers, returnSite{
			context:   context,
			state:     ex.mem.PowerOn(),
			pc:        0xe300 + uint16(index),
			registers: regs,
		})
		summary.bankCallers = append(summary.bankCallers, bankCaller{
			context: context,
			state:   ex.mem.PowerOn(),
		})
	}
	summary.callerSet = set.NewFromSlice(summary.callers)
	summary.bankCallerSet = set.NewFromSlice(summary.bankCallers)
	ex.functions[summary.entry] = []int{1}
	originalCallers := summary.callers
	originalBankCallers := summary.bankCallers
	for range 2 {
		ex.retireAnalyses()
		assert.Equal(t, originalCallers[1:], summary.callers)
		assert.Equal(t, originalBankCallers[1:], summary.bankCallers)
		assert.Len(t, summary.callerSet, 2)
		assert.Len(t, summary.bankCallerSet, 2)
		assert.False(t, summary.callerSet.Contains(originalCallers[0]))
		assert.False(t, summary.bankCallerSet.Contains(originalBankCallers[0]))
		assert.Equal(t, 0, originalCallers[0].context)
		assert.Equal(t, 0, originalBankCallers[0].context)
	}
	ex.ret(flowLocation{
		context: 1,
		state:   ex.mem.PowerOn(),
		pc:      summary.entry,
	}, registers{})
	assert.Len(t, ex.pending, 2)
	for index, work := range ex.pending {
		assert.Equal(t, originalCallers[index+1].context, work.location.context)
		assert.Equal(t, fullyKnown(byte(index+2)), work.registers.ram.read(0xff))
	}
}

func TestRetiredAnalysisReleasesMapperCaches(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	state := ex.mem.PowerOn()
	for _, context := range []int{0, 1, rootContext} {
		key := widenKey{
			context: context,
			pc:      0xe200,
		}
		ex.widened[key] = state
		ex.stateCounts[key] = 2
	}
	for range 2 {
		ex.retireAnalyses()
		assert.Len(t, ex.widened, 2)
		assert.Len(t, ex.stateCounts, 2)
		for _, context := range []int{1, rootContext} {
			key := widenKey{
				context: context,
				pc:      0xe200,
			}
			assert.Equal(t, state, ex.widened[key])
			assert.Equal(t, 2, ex.stateCounts[key])
		}
	}
}

func TestRetiredAnalysisReleasesDemandSnapshots(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	var regs registers
	for address := range 256 {
		regs.ram.write(uint16(address), fullyKnown(byte(address)))
	}
	old := demand{
		location: flowLocation{
			context: 0,
			pc:      0xe100,
		},
		values: shareRegisters(regs),
	}
	current := old
	current.location.context = 1
	oldID := ex.shareDemand(old)
	currentID := ex.shareDemand(current)
	for range 2 {
		ex.retireAnalyses()
		assert.Len(t, ex.demandIDs, 1)
		assert.Len(t, ex.demandValues, 2)
		assert.Equal(t, old.location, ex.demandValues[oldID].location)
		assert.Equal(t, registers{}, ex.demandValues[oldID].registerValues())
		assert.Equal(t, regs, ex.demandValues[currentID].registerValues())
		assert.Equal(t, currentID, ex.shareDemand(current))
		ex.serve(bankCaller{context: rootContext}, ex.demandValues[oldID])
		assert.Empty(t, ex.pending)
	}
}

func TestRetiredAnalysisReleasesOldInputVariants(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	ex.needs[0xe200] = cpuDependency(entryX)
	ex.ramNeeds[ex.functionRAMKey(mapper.Snapshot{}, 0xe200)] = ramInputs{zero: [4]uint64{1, 0, 0, 1 << 63}}
	current := callKey{
		inputs: ex.needs[0xe200],
		entry:  callEntry{pc: 0xe200},
		registers: registers{
			ram: ramConstants{supplied: ex.ramNeeds[ex.functionRAMKey(mapper.Snapshot{}, 0xe200)]},
		},
	}
	oldCPU := current
	oldRAM := current
	oldCPU.inputs = 0
	oldRAM.registers.ram.supplied = ramInputs{zero: [4]uint64{1}}
	ex.ramVariants[current] = &ramInputVariants{count: 2}
	ex.ramVariants[oldCPU] = &ramInputVariants{count: 1}
	ex.ramVariants[oldRAM] = &ramInputVariants{count: 1}
	ex.cpuVariants = make(map[callKey]*cpuInputVariants)
	for _, key := range []callKey{current, oldCPU, oldRAM} {
		ex.cpuVariants[key] = &cpuInputVariants{values: set.New[cpuInputs]()}
		ex.cpuVariants[key].values.Add(cpuInputs{fullyKnown(3)})
	}
	for range 2 {
		ex.retireAnalyses()
		assert.Len(t, ex.ramVariants, 1)
		assert.Equal(t, 2, ex.ramVariants[current].count)
		assert.Len(t, ex.cpuVariants, 1)
		assert.True(t, ex.cpuVariants[current].values.Contains(cpuInputs{fullyKnown(3)}))
	}
}

func obsoleteRAMExplorer(t *testing.T) *mappingExplorer {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.summaries = []*callSummary{{entry: 0xe100, obsolete: true}, {entry: 0xe200}}
	ex.ramNeeds[ex.functionRAMKey(mapper.Snapshot{}, 0xe100)] = ramInputs{zero: [4]uint64{1}}
	for _, summary := range ex.summaries {
		summary.demandSet = set.New[demandID]()
	}
	return ex
}
