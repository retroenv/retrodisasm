package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGuessedCallerKeepsFixedBankEntrySpeculative(t *testing.T) {
	for _, test := range []struct {
		name   string
		bank   []byte
		helper []byte
	}{
		{name: "direct call", bank: []byte{0x20, 4, 0xe1, 0x60}},
		{name: "nested call", bank: []byte{0x20, 0, 0xc2, 0x60}, helper: []byte{0x20, 4, 0xe1, 0x60}},
		{name: "tail jump", bank: []byte{0x4c, 0, 0xc2}, helper: []byte{0x4c, 4, 0xe1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x20, 0, 0x80, 0x40})
			copy(cart.PRG[0xe100:], []byte{0xa9, 7, 0x8d, 1, 0x60, 0x60})
			copy(cart.PRG[0xc200:], test.helper)
			copy(cart.PRG[0x4000:], test.bank)
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			found := false
			for _, view := range ex.results().Views {
				if view.Bank != 7 || view.Origin != 0xe000 {
					continue
				}
				found = true
				assert.True(t, slices.Contains(view.Calls, uint16(0xe100)))
				assert.False(t, slices.Contains(view.Speculative, uint16(0xe100)))
				assert.True(t, slices.Contains(view.Speculative, uint16(0xe104)))
				assert.False(t, slices.Contains(view.KnownCode, uint16(0xe104)))
			}
			assert.True(t, found)
		})
	}
}

func TestKnownCallerUpgradesGuessedFixedBankEntry(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe100] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for _, speculative := range []bool{true, false} {
		ex.call(flowLocation{
			context:     rootContext,
			state:       mem.PowerOn(),
			pc:          0xe000,
			speculative: speculative,
		}, 0xe003, 0xe100, registers{})
		assert.NoError(t, ex.explore(t.Context()))
		views := ex.results().Views
		assert.Len(t, views, 1)
		assert.True(t, slices.Contains(views[0].Calls, uint16(0xe100)))
		assert.Equal(t, speculative, slices.Contains(views[0].Speculative, uint16(0xe100)))
		assert.Equal(t, !speculative, slices.Contains(views[0].KnownCode, uint16(0xe100)))
	}
	assert.Len(t, ex.summaries, 2)
}

func TestFunctionReturnsKeepPathOrigins(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for _, address := range []int{0xe210, 0xe300} {
		cart.PRG[address] = 0x60
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	state := ex.mem.PowerOn()
	ex.callFrom(0xe300, returnSite{
		context: rootContext,
		state:   state,
		pc:      0xe210,
	})
	context := ex.functions[0xe300][0]
	ex.pending = nil
	for _, speculative := range []bool{true, false} {
		ex.ret(flowLocation{
			context:     context,
			state:       state,
			pc:          0xe300,
			speculative: speculative,
		}, registers{})
	}
	assert.Len(t, ex.summaries[context].exits, 2)
	assert.Len(t, ex.pending, 2)
	assert.True(t, ex.pending[0].location.speculative)
	assert.False(t, ex.pending[1].location.speculative)
}

func TestBankRequestsKeepPathOrigins(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	d := demand{location: flowLocation{
		context: rootContext,
		state:   ex.mem.PowerOn(),
		pc:      0xe200,
	}}
	for _, speculative := range []bool{true, false} {
		d.location.speculative = speculative
		assert.False(t, ex.repeatBankRequest(d, 1))
		assert.True(t, ex.repeatBankRequest(d, 1))
	}
}

func TestSeedEntriesKeepPathOrigins(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe200] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	entry := mapper.Entry{
		State:       ex.mem.PowerOn(),
		Address:     0xe200,
		Speculative: true,
	}
	for _, speculative := range []bool{true, false} {
		entry.Speculative = speculative
		assert.Equal(t, []mapper.Entry{entry}, ex.unexplored([]mapper.Entry{entry}))
		ex.seedEntries([]mapper.Entry{entry})
		assert.NoError(t, ex.explore(t.Context()))
		assert.Empty(t, ex.unexplored([]mapper.Entry{entry}))
		views := ex.results().Views
		assert.Len(t, views, 1)
		assert.Equal(t, speculative, slices.Contains(views[0].Speculative, entry.Address))
		assert.Equal(t, !speculative, slices.Contains(views[0].KnownCode, entry.Address))
	}
}

func TestKnownEntryCoversLaterGuessedSeed(t *testing.T) {
	ex := obsoleteRAMExplorer(t)
	entry := mapper.Entry{
		State:   ex.mem.PowerOn(),
		Address: 0xe200,
	}
	ex.seedEntries([]mapper.Entry{entry})
	assert.NoError(t, ex.explore(t.Context()))
	entry.Speculative = true
	assert.Empty(t, ex.unexplored([]mapper.Entry{entry}))
}
