package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestMarkedEntryDoesNotProveJumpWasExplored(t *testing.T) {
	for _, speculative := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		cart.PRG[0xe000] = 0x60
		copy(cart.PRG[0xe100:], []byte{0x4c, 0, 0xe2})
		copy(cart.PRG[0xe200:], []byte{0xa9, 2, 0x60})
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		builder := dis.mapper.NewViewBuilder()
		state := dis.mapper.PowerOn()
		builder.Add(state, 0xe000, mapper.HandlerLocation)
		builder.Add(state, 0xe000, mapper.CodeLocation)
		kind := mapper.EntryLocation
		if speculative {
			kind = mapper.SpeculativeLocation
		}

		builder.Add(state, 0xe100, kind)
		views := builder.Views()
		assert.Len(t, views, 1)
		index := newExplorationIndex(mapper.Exploration{
			Views: views,
		})
		next, err := dis.newViewAnalysis(t.Context(), views[0], index, nil)
		assert.NoError(t, err)
		assert.NoError(t, next.discover(t.Context()))
		assert.Equal(t, "lda #$02", next.mapper.OffsetInfo(0xe200).Code)
		destinations := next.unexploredEntries()
		assert.Len(t, destinations, 1)
		assert.Equal(t, uint16(0xe200), destinations[0].address)
		assert.Equal(t, speculative, destinations[0].speculative)
	}
}

func TestAnalyzedJumpKeepsItsMappingFlow(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], []byte{0x4c, 0, 0xe2})
	copy(cart.PRG[0xe200:], []byte{0xa9, 2, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	builder := dis.mapper.NewViewBuilder()
	state := dis.mapper.PowerOn()
	builder.Add(state, 0xe100, mapper.SpeculativeLocation)
	marked := builder.Views()[0]
	builder.Add(state, 0xe100, mapper.SpeculativeCodeLocation)
	analyzed := builder.Views()[0]
	for _, views := range [][]mapper.View{{marked, analyzed}, {analyzed, marked}} {
		index := newExplorationIndex(mapper.Exploration{
			Views: views,
		})
		next, err := dis.newViewAnalysis(t.Context(), analyzed, index, nil)
		assert.NoError(t, err)
		assert.NoError(t, next.discover(t.Context()))
		assert.Empty(t, next.mapper.OffsetInfo(0xe200).Code)
		assert.Empty(t, next.unexploredEntries())
	}
}

func TestMarkedJumpKeepsPrimaryInstructionOperands(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], []byte{0x4c, 3, 0xe2})
	copy(cart.PRG[0xe200:], []byte{0xa9, 1, 0x29, 0xa4, 0x98, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	builder := dis.mapper.NewViewBuilder()
	state := dis.mapper.PowerOn()
	builder.Add(state, 0xe200, mapper.EntryLocation)
	builder.Add(state, 0xe100, mapper.SpeculativeLocation)
	views := builder.Views()
	index := newExplorationIndex(mapper.Exploration{
		Views: views,
	})
	next, err := dis.newViewAnalysis(t.Context(), views[0], index, nil)
	assert.NoError(t, err)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "and #$A4", next.mapper.OffsetInfo(0xe202).Code)
	assert.Equal(t, "tya", next.mapper.OffsetInfo(0xe204).Code)
	assert.Empty(t, next.mapper.OffsetInfo(0xe203).Data)
	assert.False(t, next.branchDestinations.Contains(0xe203))
	assert.Empty(t, next.unexploredEntries())
}
