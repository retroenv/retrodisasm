package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

// Other table entries supply code boundaries without selecting their banks.
func TestKnownDispatchDoesNotExecuteOtherEntries(t *testing.T) {
	for _, highFirst := range []bool{false, true} {
		for _, step := range []byte{0xe8, 0xca} {
			test := stepDispatchTest{
				load:      0xbd,
				store:     0x85,
				step:      step,
				firstHigh: highFirst,
			}
			cart := stepDispatchCartridge(test)
			index := byte(0)
			if step == 0xca {
				index = 1
			}
			copy(cart.PRG[0xe000:], []byte{0xa9, index, 0x85, 0x11, 0xa6, 0x11, 0x20, 0, 0xe1, 0x40})
			cart.PRG[0xe300] = 0x60
			copy(cart.PRG[0xe320:], []byte{0xa9, 3, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.False(t, ex.limited)
			assert.True(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe320))
			assert.False(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe340))
			assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
			for loc := range ex.seen {
				assert.NotEqual(t, uint16(0xe320), loc.pc)
			}
		}
	}
}
