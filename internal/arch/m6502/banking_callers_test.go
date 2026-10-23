package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestSharedBankCallerKeepsReturnRAM(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe100] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	state := mem.PowerOn()
	for index := range 2 {
		var regs registers
		regs.ram.write(0x10, fullyKnown(byte(index+1)))
		ex.callFrom(0xe100, returnSite{
			context:   rootContext,
			state:     state,
			pc:        0xe200 + uint16(index)*0x100,
			registers: regs,
		})
	}
	assert.Len(t, ex.summaries, 1)
	summary := ex.summaries[0]
	assert.Len(t, summary.callers, 2)
	assert.Len(t, summary.bankCallers, 1)
	ex.pending = nil
	ex.ret(flowLocation{
		context: 0,
		state:   mem.Inherit(state, 0),
		pc:      0xe100,
	}, registers{})
	assert.Len(t, ex.pending, 2)
	for index, work := range ex.pending {
		assert.Equal(t, uint16(0xe200+index*0x100), work.location.pc)
		assert.Equal(t, fullyKnown(byte(index+1)), work.registers.ram.read(0x10))
	}
}

func TestBankRequestsKeepWeakerRAMInformation(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	loc := flowLocation{
		context: 1,
		state:   ex.mem.PowerOn(),
		pc:      0xe200,
	}
	var first registers
	first.ram.write(0xff, fullyKnown(1))
	d := demand{
		location: loc,
		values:   shareRegisters(first),
	}
	assert.False(t, ex.repeatBankRequest(d, 1))
	assert.True(t, ex.repeatBankRequest(d, 1))
	second := first
	second.ram.write(0xff, fullyKnown(2))
	d.values = shareRegisters(second)
	assert.False(t, ex.repeatBankRequest(d, 1))
	d.values = shareRegisters(first)
	assert.True(t, ex.repeatBankRequest(d, 1))
	d.values = shareRegisters(second)
	assert.True(t, ex.repeatBankRequest(d, 1))
	d.values = shareRegisters(registers{})
	assert.False(t, ex.repeatBankRequest(d, 1))
	assert.True(t, ex.repeatBankRequest(d, 1))
}

func TestBankRequestsRepeatAfterMappingOrCallChanges(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	d := demand{location: flowLocation{
		context: 1,
		state:   ex.mem.PowerOn(),
		pc:      0xe200,
		branch:  true,
	}}
	assert.False(t, ex.repeatBankRequest(d, 1))
	assert.False(t, ex.repeatBankRequest(d, 2))
	key := widenKey{
		context: d.location.context,
		pc:      d.location.pc,
	}
	ex.widened[key] = mapper.Snapshot{}
	assert.False(t, ex.repeatBankRequest(d, 1))
	ex.widened[key] = d.location.state
	assert.False(t, ex.repeatBankRequest(d, 1))
	ex.callTarget.Add(d.location.pc)
	assert.False(t, ex.repeatBankRequest(d, 1))
	assert.True(t, ex.repeatBankRequest(d, 1))
}

func TestBankRequestCachesKeepContextsSeparate(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	d := demand{location: flowLocation{
		state: ex.mem.PowerOn(),
		pc:    0xe200,
	}}
	for _, context := range []int{rootContext, 0, 1} {
		d.location.context = context
		assert.False(t, ex.repeatBankRequest(d, 1))
		assert.True(t, ex.repeatBankRequest(d, 1))
		d.location.branch = true
		assert.False(t, ex.repeatBankRequest(d, 1))
		d.location.branch = false
	}
	ex.retireAnalyses()
	assert.Empty(t, ex.summaries[0].bankRequests)
	assert.Len(t, ex.rootBankRequests, 2)
	assert.Len(t, ex.summaries[1].bankRequests, 2)
	assert.True(t, ex.repeatBankRequest(d, 1))
}

func TestBankDemandsKeepImmutableRegisterSnapshots(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	loc := flowLocation{
		context: 1,
		state:   ex.mem.PowerOn(),
		pc:      0xe200,
	}
	var first, second registers
	for address := range 256 {
		first.ram.write(uint16(address), fullyKnown(byte(address)))
		second.ram.write(uint16(255-address), fullyKnown(byte(255-address)))
	}
	for _, regs := range []registers{first, second} {
		ex.suspend(flowWork{
			location:  loc,
			registers: regs,
		}, 1)
	}
	assert.Len(t, ex.summaries[1].demands, 1)
	firstID := ex.summaries[1].demands[0]
	ex.callFrom(0xe300, returnSite{
		context: rootContext,
		state:   loc.state,
		pc:      0xe400,
	})
	ex.addDemand(2, ex.demandValues[firstID])
	assert.Equal(t, []demandID{firstID}, ex.summaries[2].demands)
	assert.Len(t, ex.demandValues, 1)
	second.ram.write(0xff, knownByte{})
	ex.suspend(flowWork{
		location:  loc,
		registers: second,
	}, 1)
	assert.Len(t, ex.summaries[1].demands, 2)
	assert.Equal(t, first, ex.demandValues[ex.summaries[1].demands[0]].registerValues())
	assert.Equal(t, second, ex.demandValues[ex.summaries[1].demands[1]].registerValues())
	assert.Equal(t, registers{}, (demand{}).registerValues())
}
