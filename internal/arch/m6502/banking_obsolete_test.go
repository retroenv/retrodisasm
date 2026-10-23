package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestObsoleteRAMAnalysisStopsBeforeBankResolution(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	ex.step(flowWork{location: flowLocation{
		context: 0,
		state:   ex.mem.Inherit(ex.mem.PowerOn(), 0),
		pc:      0x8000,
	}})
	assert.Empty(t, ex.demands)
	assert.Empty(t, ex.pending)
}

func TestObsoleteRAMAnalysisDoesNotPropagate(t *testing.T) {
	for _, action := range []string{"call", "source demand", "caller demand", "serve", "serve source", "return"} {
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
				ex.serve(site, d)

			case "serve source":
				site.context = rootContext
				d.location.context = 0
				ex.serve(site, d)

			case "return":
				ex.returnTo(site, site.state, registers{})
			}
			assert.Empty(t, ex.contexts)
			assert.Empty(t, ex.demands)
			assert.Empty(t, ex.pending)
			assert.Empty(t, ex.marks)
		})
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
	ex.summaries = []*callSummary{{entry: 0xe100}, {entry: 0xe200}}
	ex.ramNeeds[0xe100] = ramInputs{1}
	return ex
}
