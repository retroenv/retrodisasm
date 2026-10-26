package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// A later round can lose register values without changing an inline call.
func TestMappingRoundKeepsInlineCallBoundary(t *testing.T) {
	inline := mapper.Stop{
		Physical: 0x2100,
		Address:  0x8100,
		Windows:  0xf0,
		Inline:   true,
	}
	ordinary := mapper.Stop{
		Physical: 0x2200,
		Address:  0x8200,
		Windows:  0x10,
	}
	rounds := &mappingRounds{}
	first := mapper.Exploration{Stops: []mapper.Stop{ordinary, inline}}
	rounds.retainEntries(&first)
	assert.Len(t, first.Stops, 2)
	second := mapper.Exploration{}
	rounds.retainEntries(&second)
	assert.Equal(t, []mapper.Stop{inline}, second.Stops)
	limited := mapper.Exploration{Limited: true}
	rounds.retainEntries(&limited)
	assert.Empty(t, limited.Stops)
	third := mapper.Exploration{Stops: []mapper.Stop{inline}}
	rounds.retainEntries(&third)
	assert.Equal(t, []mapper.Stop{inline}, third.Stops)
}

func TestRetainedInlineBoundaryUsesPhysicalBank(t *testing.T) {
	view := mapper.Mapping{-1, -1, -1, -1, 0x2000, -1, -1, -1}
	stop := mapper.Stop{
		Physical: 0x2100,
		Address:  0x8100,
		Windows:  0xf0,
		Inline:   true,
	}
	rounds := &mappingRounds{}
	first := mapper.Exploration{Stops: []mapper.Stop{stop}}
	rounds.retainEntries(&first)
	next := mapper.Exploration{}
	rounds.retainEntries(&next)
	index := newExplorationIndex(next)
	assert.Equal(t, []uint16{0x8100}, index.viewStops(view))
	view[4] = 0x4000
	assert.Empty(t, index.viewStops(view))
}

func TestRetainedInlineBoundaryKeepsKnownContinuation(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0xa9, 0x42, 0x60})
	cart.PRG[0xe100] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:      7,
		Origin:    0xe000,
		State:     dis.mapper.PowerOn(),
		Mapping:   dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries:   []uint16{0xe000, 0xe003},
		Code:      []uint16{0xe000, 0xe003, 0xe005, 0xe100},
		KnownCode: []uint16{0xe000, 0xe003, 0xe005, 0xe100},
	}
	rounds := &mappingRounds{}
	first := mapper.Exploration{Stops: []mapper.Stop{{
		Physical: 0xe000,
		Address:  0xe000,
		Windows:  0xf0,
		Inline:   true,
	}}}
	rounds.retainEntries(&first)
	next := mapper.Exploration{Views: []mapper.View{view}}
	rounds.retainEntries(&next)
	index := newExplorationIndex(next)
	child, err := dis.newViewAnalysis(t.Context(), view, index, index.viewStops(view.Mapping))
	assert.NoError(t, err)
	app, err := child.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$42", app.PRG[7].Offsets[3].Code)
}
