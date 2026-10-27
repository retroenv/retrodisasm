package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestMappedRootsKeepPhysicalBanks(t *testing.T) {
	mem, ex := entryPathTestExplorer(t)
	entries := make([]mapper.Entry, 0, 4)
	for bank := range 4 {
		states := mem.ResolveROM(mem.PowerOn(), 0x8000, bank*0x8000)
		assert.Len(t, states, 1)
		entries = append(entries, mapper.Entry{
			State:   states[0],
			Address: 0x8000,
		})
	}

	ex.seedEntries(entries)
	ex.seedEntries(entries)
	assert.Len(t, ex.pending, 4)
	assert.NoError(t, ex.explore(t.Context()))
	views := ex.results().Views
	assert.Len(t, views, 4)
	for _, view := range views {
		assert.True(t, view.Bank < 4)
		assert.True(t, slices.Contains(view.Code, uint16(0x8000)))
	}
}

func TestMappedWindowRootsKeepPhysicalBanks(t *testing.T) {
	const bankSize = 0x2000
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 4 {
		cart.PRG[bank*bankSize] = 0x60
	}

	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for bank := range 4 {
		state, handled := mem.Write(mem.PowerOn(), 0xa000, byte(bank))
		assert.True(t, handled)
		ex.seedEntries([]mapper.Entry{
			{
				State:   state,
				Address: 0x8000,
			},
		})
	}

	assert.NoError(t, ex.explore(t.Context()))
	var knownBanks []int
	for loc := range ex.seen {
		if loc.pc != 0x8000 || loc.speculative {
			continue
		}
		state := loc.state.WithoutGuesses()
		if physical, mapped := mem.Mapping(state).Physical(loc.pc); mapped {
			knownBanks = append(knownBanks, physical)
		}
	}

	assert.Len(t, knownBanks, 4)
	views := ex.results().Views
	assert.Len(t, views, 4)
	for _, view := range views {
		assert.Equal(t, 1, view.Known)
		assert.True(t, slices.Contains(view.Code, uint16(0x8000)))
	}
}

func TestUnmappedRootCanGuessBanks(t *testing.T) {
	mem, ex := entryPathTestExplorer(t)
	ex.seedEntries([]mapper.Entry{
		{
			State:       mem.PowerOn(),
			Address:     0x8000,
			Speculative: true,
		},
	})
	assert.NoError(t, ex.explore(t.Context()))
	views := ex.results().Views
	assert.Len(t, views, 5)
	for _, view := range views {
		assert.True(t, slices.Contains(view.Speculative, uint16(0x8000)))
	}
}

func TestSpeculativeRootsKeepTheMergeLimit(t *testing.T) {
	mem, ex := entryPathTestExplorer(t)
	for bank := range 4 {
		states := mem.ResolveROM(mem.PowerOn(), 0x8000, bank*0x8000)
		assert.Len(t, states, 1)
		ex.seedEntries([]mapper.Entry{
			{
				State:       states[0],
				Address:     0x8000,
				Speculative: true,
			},
		})
	}

	assert.NoError(t, ex.explore(t.Context()))
	assert.NotEmpty(t, ex.widened)
}

func TestStaticRootsCanMergeOtherWindows(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe100] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	state, handled := mem.Write(mem.PowerOn(), 0x8000, 6)
	assert.True(t, handled)
	for bank := range byte(4) {
		next, written := mem.Write(state, 0x8001, bank)
		assert.True(t, written)
		ex.seedEntries([]mapper.Entry{
			{
				State:   next,
				Address: 0xe100,
			},
		})
	}

	assert.NoError(t, ex.explore(t.Context()))
	views := ex.results().Views
	assert.Len(t, views, 1)
	assert.Equal(t, -1, views[0].Mapping[4])
	assert.Equal(t, 0xe000, views[0].Mapping[7])
	assert.NotEmpty(t, ex.widened)
}

func TestRootWideningKeepsUnmappedCodeSeparate(t *testing.T) {
	mem, ex := entryPathTestExplorer(t)
	loc := flowLocation{
		context: rootContext,
		state:   mem.PowerOn(),
		pc:      0x8000,
	}
	unmapped := ex.wideningKey(loc)
	assert.Equal(t, -1, unmapped.physical)
	states := mem.ResolveROM(loc.state, loc.pc, 0)
	assert.Len(t, states, 1)
	loc.state = states[0]
	mapped := ex.wideningKey(loc)
	assert.Equal(t, 0, mapped.physical)
	assert.NotEqual(t, unmapped, mapped)
}

func TestRootWideningKeepsFunctionMerges(t *testing.T) {
	mem, ex := entryPathTestExplorer(t)
	first := mem.ResolveROM(mem.PowerOn(), 0x8000, 0)
	second := mem.ResolveROM(mem.PowerOn(), 0x8000, 0x8000)
	assert.Len(t, first, 1)
	assert.Len(t, second, 1)
	loc := flowLocation{
		context: 0,
		state:   first[0],
		pc:      0x8000,
	}
	key := ex.wideningKey(loc)
	loc.state = second[0]
	assert.Equal(t, key, ex.wideningKey(loc))
}

func entryPathTestExplorer(t *testing.T) (*mapper.Mapper, *mappingExplorer) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 7,
		PRG:    make([]byte, 5*0x8000),
	}
	for bank := range 5 {
		cart.PRG[bank*0x8000] = 0x60
	}

	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)

	return mem, newMappingExplorer(mem, mapper.ExplorationHints{}, false)
}
