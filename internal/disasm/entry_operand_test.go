package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestEntryMarkerCannotOverrideAnalyzedOperand(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	copy(cart.PRG[0xe000:], []byte{0x20, 3, 0xe1, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 1, 0x29, 0xea, 0x60})
	dis := newNESTestProgram(t, cart)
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
	next := newTestViewAnalysis(t, dis, views[0], views...)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "and #$EA", next.mapper.OffsetInfo(0xe102).Code)
	assert.Empty(t, next.mapper.OffsetInfo(0xe103).Code)
	assert.False(t, next.branchDestinations.Contains(0xe103))
}
