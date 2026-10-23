package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreKeepsVectorEntryKinds(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x40})
	cart.PRG[0xe100] = 0x60
	copy(cart.PRG[0xfffa:], []byte{0, 0xe1, 0, 0xe0, 0, 0xe0})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	found := false
	for _, view := range ex.results().Views {
		if view.Bank == 7 && view.Origin == 0xe000 {
			assert.Equal(t, []uint16{0xe000, 0xe100}, view.Handlers)
			found = true
		}
	}
	assert.True(t, found)
}
