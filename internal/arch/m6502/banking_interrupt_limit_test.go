package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestLimitedExplorationKeepsInterruptHandlerEntries(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe100] = 0x40
	cart.PRG[0xe200] = 0x40
	copy(cart.PRG[0xfffa:], []byte{0, 0xe1, 0, 0xe0, 0, 0xe2})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.limited = true
	assert.NoError(t, ex.exploreInterrupts(t.Context()))
	result := ex.results()
	assert.True(t, result.Limited)
	var handlers []uint16
	for _, view := range result.Views {
		handlers = append(handlers, view.Handlers...)
	}

	assert.True(t, slices.Contains(handlers, 0xe100))
	assert.True(t, slices.Contains(handlers, 0xe200))
	assert.Empty(t, ex.seen)
	assert.Empty(t, ex.pending)
}
