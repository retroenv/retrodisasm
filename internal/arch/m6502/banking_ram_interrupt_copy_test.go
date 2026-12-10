package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMInterruptRequestsCopiedRAMBytes(t *testing.T) {
	for _, source := range []uint16{0x210, 0x6010} {
		cart := ramInterruptTestCart(0x300, []byte{
			0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, byte(source), byte(source >> 8),
			0xa9, 0xe2, 0x8d, byte(source + 1), byte((source + 1) >> 8),
			0x20, 0, 0xe1, 0x60,
		})
		copy(cart.PRG[0xe100:], []byte{
			0xad, byte(source), byte(source >> 8), 0x8d, 1, 3,
			0xad, byte(source + 1), byte((source + 1) >> 8), 0x8d, 2, 3, 0x4c, 0x0c, 0xe1,
		})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
			return true
		}, 0xe200))
	}
}
