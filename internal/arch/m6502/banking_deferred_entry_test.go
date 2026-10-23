package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestDeferredModeKeepsEntryMarker(t *testing.T) {
	for _, speculative := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 4,
			PRG:    make([]byte, 0x8000),
		}
		cart.PRG[0x4100] = 0x60
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		mode, handled := mem.Write(mem.PowerOn(), 0x8000, 0)
		assert.True(t, handled)
		ex.observeModes(mode)
		ex.seedEntries([]mapper.Entry{{State: mem.PowerOn(), Address: 0xc100, Speculative: speculative}})
		assert.NoError(t, ex.explore(t.Context()))
		views := ex.results().Views
		assert.Len(t, views, 1)
		assert.Equal(t, !speculative, slices.Contains(views[0].Entries, uint16(0xc100)))
		assert.Equal(t, speculative, slices.Contains(views[0].Speculative, uint16(0xc100)))
	}
}
