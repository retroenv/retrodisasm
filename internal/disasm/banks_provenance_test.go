package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestSpeculativeDestinationsKeepOriginsAcrossRounds(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xe100:], []byte{0x20, 0, 0x80, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:        7,
		Origin:      0xe000,
		State:       state,
		Mapping:     dis.mapper.Mapping(state),
		Entries:     []uint16{0xe000},
		Speculative: []uint16{0xe100},
	}
	index := newExplorationIndex(mapper.Exploration{})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	assert.NoError(t, next.discover(t.Context()))
	assert.False(t, next.speculativeFlow)
	destinations := next.unexploredEntries()
	assert.Equal(t, []explorationDestination{{address: 0x8000, speculative: true}}, destinations)
	seeded := set.New[explorationKey]()
	for _, speculative := range []bool{true, false} {
		destinations[0].speculative = speculative
		entries := index.newEntries(dis.mapper, view, destinations, seeded)
		assert.NotEmpty(t, entries)
		for _, entry := range entries {
			assert.Equal(t, uint16(0x8000), entry.Address)
			assert.Equal(t, speculative, entry.Speculative)
		}
		assert.Empty(t, index.newEntries(dis.mapper, view, destinations, seeded))
	}
	destinations[0].speculative = true
	assert.Empty(t, index.newEntries(dis.mapper, view, destinations, seeded))
}

func TestExplorationDestinationsKeepKnownEvidence(t *testing.T) {
	dis := &Disasm{explorationEntries: set.New[explorationEntry]()}
	for _, entry := range []explorationEntry{
		{address: 0x8010, table: true, speculative: true},
		{address: 0x8010, table: true},
		{address: 0x8020, table: true, speculative: true},
	} {
		dis.explorationEntries.Add(entry)
	}
	assert.Equal(t, []explorationDestination{
		{address: 0x8010},
		{address: 0x8020, speculative: true},
	}, dis.unexploredEntries())
}

func TestKnownDestinationCanUpgradeExploredGuess(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:    7,
		Origin:  0xe000,
		State:   state,
		Mapping: dis.mapper.Mapping(state),
		Code:    []uint16{0xe200},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	seeded := set.New[explorationKey]()
	guessed := []explorationDestination{{address: 0xe200, speculative: true}}
	known := []explorationDestination{{address: 0xe200}}
	assert.Empty(t, index.newEntries(dis.mapper, view, guessed, seeded))
	assert.NotEmpty(t, index.newEntries(dis.mapper, view, known, seeded))
	view.KnownCode = view.Code
	index = newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	assert.Empty(t, index.newEntries(dis.mapper, view, known, set.New[explorationKey]()))
}

func TestExploredOpcodeKeepsLocationAndProvenance(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 0x10000),
	}
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	physical, ok := dis.mapper.Resolve(0x8003)
	assert.True(t, ok)
	dis.explored = set.NewFromSlice([]uint64{codeKey(physical, 0x8003)})
	dis.knownExplored = set.New[uint64]()
	assert.False(t, dis.IsExploredOpcode(0x8003))
	dis.speculativeFlow = true
	assert.True(t, dis.IsExploredOpcode(0x8003))
	dis.knownExplored = set.NewFromSlice([]uint64{codeKey(physical, 0x8003)})
	for _, speculative := range []bool{false, true} {
		dis.speculativeFlow = speculative
		assert.True(t, dis.IsExploredOpcode(0x8003))
		assert.False(t, dis.IsExploredOpcode(0x8004))
		assert.False(t, dis.IsExploredOpcode(0x6003))
	}
	assert.NoError(t, dis.mapper.SelectState(1))
	other, ok := dis.mapper.Resolve(0x8003)
	assert.True(t, ok)
	assert.NotEqual(t, physical, other)
	assert.False(t, dis.IsExploredOpcode(0x8003))
	assert.NoError(t, dis.mapper.SelectState(3))
	physical, ok = dis.mapper.Resolve(0x8003)
	assert.True(t, ok)
	alias, ok := dis.mapper.Resolve(0xc003)
	assert.True(t, ok)
	assert.Equal(t, physical, alias)
	dis.explored.Add(codeKey(physical, 0x8003))
	dis.knownExplored.Add(codeKey(physical, 0x8003))
	assert.True(t, dis.IsExploredOpcode(0x8003))
	assert.False(t, dis.IsExploredOpcode(0xc003))
}

func TestPhysicalCodeEvidenceKeepsBanksAndProvenance(t *testing.T) {
	mapping := mapper.Mapping{-1, -1, -1, -1, 0, 0x2000, 0x4000, 0x6000}
	alias := mapping
	alias[6] = mapping[4]
	other := mapping
	other[4] = 0x8000
	index := newExplorationIndex(mapper.Exploration{
		Views: []mapper.View{
			{Mapping: mapping, Code: []uint16{0x8000, 0x8001}, KnownCode: []uint16{0x8000}},
			{Mapping: alias, Code: []uint16{0xc000, 0xc001}, KnownCode: []uint16{0xc001}},
			{Mapping: other, Code: []uint16{0x8000}},
		},
	})
	assert.Equal(t, []int{0, 1, 0x8000}, index.physicalCodeList)
	assert.Equal(t, []int{0, 1}, index.knownPhysicalCodeList)
	assert.True(t, index.physicalCode.Contains(0x8000))
	assert.False(t, index.knownPhysicalCode.Contains(0x8000))
	assert.True(t, index.knownCode.Contains(codeKey(1, 0xc001)))
	assert.False(t, index.knownCode.Contains(codeKey(1, 0x8001)))
}
