package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestWordCounterHelperKeepsCallerPointer(t *testing.T) {
	for _, base := range []uint16{0x10, 0x210, 0x6010} {
		for _, decrement := range []bool{false, true} {
			t.Run(fmt.Sprintf("%04X/decrement=%t", base, decrement), func(t *testing.T) {
				initial := uint16(0xe1ff)
				target := uint16(0xe200)
				code := []byte{0xee, byte(base), byte(base >> 8), 0xd0, 3,
					0xee, byte(base + 1), byte((base + 1) >> 8), 0x60}
				if decrement {
					initial = 0xe300
					target = 0xe2ff
					code = []byte{0xad, byte(base), byte(base >> 8), 0xd0, 3,
						0xce, byte(base + 1), byte((base + 1) >> 8),
						0xce, byte(base), byte(base >> 8), 0x60}
				}
				cart := ramInterruptTestCart(0, []byte{
					0xa9, byte(initial), 0x8d, byte(base), byte(base >> 8),
					0xa9, byte(initial >> 8), 0x8d, byte(base + 1), byte((base + 1) >> 8),
					0x20, 0, 0xe1, 0x6c, byte(base), byte(base >> 8),
				})
				copy(cart.PRG[0xe100:], code)
				copy(cart.PRG[target:], []byte{0xa9, 1, 0x60})
				mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
				assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
					return true
				}, target))
			})
		}
	}
}
