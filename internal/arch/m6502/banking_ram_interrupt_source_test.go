package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMInterruptRequestsStoredRAMSources(t *testing.T) {
	for _, source := range []uint16{0x210, 0x6010} {
		cart := ramInterruptTestCart(0x300, []byte{
			0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 1, 0x8d, byte(source), byte(source >> 8),
			0x20, 0, 0xe1, 0x60,
		})
		copy(cart.PRG[0xe100:], []byte{
			0xae, byte(source), byte(source >> 8), 0xbd, 0, 0xe3, 0x8d, 1, 3,
			0xbd, 2, 0xe3, 0x8d, 2, 3, 0x4c, 0x0f, 0xe1,
		})
		copy(cart.PRG[0xe300:], []byte{0, 0, 0, 0xe2})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
			return true
		}, 0xe200))
	}
}
