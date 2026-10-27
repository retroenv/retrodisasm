package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/arch/m6502"
	"github.com/retroenv/retrodisasm/internal/assembler/ca65"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/arch/system/nes/parameter"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/log"
	"github.com/retroenv/retrogolib/set"
)

func TestResolveEntryUsesViewModes(t *testing.T) {
	// The view state shares the unknown swap mode of the power-on code. The
	// view states after the mode write use swap mode 1, thus a destination
	// at $C000 starts only in swap mode 1.
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 8*0x2000),
	}
	ar := m6502.New(log.NewTestLogger(t), parameter.New(ca65.ParamConfig))
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	written, _ := mem.Write(mem.PowerOn(), 0x8000, 0x46)
	view := mapper.View{
		State: mem.PowerOn(),
		Modes: []mapper.Snapshot{mem.Modes(written)},
	}

	// Swap mode 0 maps the second-last bank at $C000, and in swap mode 1
	// R6 can select it.
	physical := 6 * 0x2000
	assert.Len(t, mem.ResolveROM(view.State, 0xc000, physical), 2)
	states := resolveEntry(mem, view, 0xc000, physical)
	assert.Len(t, states, 1)
	assert.Equal(t, mem.Modes(written), mem.Modes(states[0]))
}

func TestStaticEntryDoesNotKeepUnrelatedCallerBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 1,
		PRG:    make([]byte, 0x20000),
	}
	ar := m6502.New(log.NewTestLogger(t), parameter.New(ca65.ParamConfig))
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	caller := mem.PowerOn()
	for range 5 {
		caller, _ = mem.Write(caller, 0xe000, 0)
	}
	state := mem.Bind(mem.Inherit(caller, 0), caller, 0xff)
	view := mapper.View{
		Bank:    0,
		Origin:  0x8000,
		State:   state,
		Mapping: mem.Mapping(state),
	}
	index := newExplorationIndex(mapper.Exploration{})
	entries := index.newEntries(mem, view, []explorationDestination{
		{
			address: 0x8100,
		},
		{
			address: 0xc100,
		},
	}, set.New[explorationKey]())
	assert.Len(t, entries, 2)

	// The entry in bank 0 still needs the caller's bank selection.
	physical, mapped := mem.Mapping(entries[0].State.WithoutGuesses()).Physical(0x8100)
	assert.True(t, mapped)
	assert.Equal(t, 0x100, physical)

	// The fixed-bank entry has no caller. A later call to $8000 must not
	// treat bank 0 as known only because another view supplied the entry.
	_, mapped = mem.ReadSnapshot(entries[1].State, 0x8000)
	assert.False(t, mapped)
	physical, mapped = mem.Mapping(entries[1].State.WithoutGuesses()).Physical(0xc100)
	assert.True(t, mapped)
	assert.Equal(t, 0x1c100, physical)
}

func TestUnmappedStaticEntryKeepsWindowsForCodeProbe(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x20000),
	}
	ar := m6502.New(log.NewTestLogger(t), parameter.New(ca65.ParamConfig))
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	caller, _ := mem.Write(mem.PowerOn(), 0x8000, 6)
	caller, _ = mem.Write(caller, 0x8001, 2)
	state := mem.Bind(mem.Inherit(caller, 0), caller, 0xff)
	view := mapper.View{
		Bank:    2,
		Origin:  0x8000,
		State:   state,
		Mapping: mem.Mapping(state),
	}
	index := newExplorationIndex(mapper.Exploration{})
	entries := index.newEntries(mem, view, []explorationDestination{
		{
			address: 0xa000,
		},
	}, set.New[explorationKey]())
	assert.Len(t, entries, 1)
	assert.Equal(t, state, entries[0].State)
	assert.Equal(t, 0x4000, mem.Mapping(entries[0].State)[4])
	assert.Equal(t, -1, mem.Mapping(entries[0].State)[5])
}
