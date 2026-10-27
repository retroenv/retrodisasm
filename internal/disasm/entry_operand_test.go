package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestEntryMarkerCannotOverrideAnalyzedOperand(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x20, 3, 0xe1, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 1, 0x29, 0xea, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	builder := dis.mapper.NewViewBuilder()
	state := dis.mapper.PowerOn()
	for _, entry := range []uint16{0xe000, 0xe100} {
		builder.Add(state, entry, mapper.SpeculativeLocation)
	}
	for _, address := range []uint16{0xe100, 0xe102, 0xe104} {
		builder.Add(state, address, mapper.SpeculativeCodeLocation)
	}
	builder.Add(state, 0xe103, mapper.SpeculativeCallLocation)
	views := builder.Views()
	index := newExplorationIndex(mapper.Exploration{
		Views: views,
	})
	next, err := dis.newViewAnalysis(t.Context(), views[0], index, nil)
	assert.NoError(t, err)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "and #$EA", next.mapper.OffsetInfo(0xe102).Code)
	assert.Empty(t, next.mapper.OffsetInfo(0xe103).Code)
	assert.False(t, next.branchDestinations.Contains(0xe103))
}
