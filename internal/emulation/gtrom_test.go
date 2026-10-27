package emulation

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestRunRecordsGTROMBankChanges(t *testing.T) {
	for _, port := range []uint16{0x5000, 0x7fff} {
		cart := newCartridge(111, 0x10000, 0)
		copy(cart.PRG, []byte{0xa9, 0xf1, 0x8d, byte(port), byte(port >> 8)})
		copy(cart.PRG[0x8005:], []byte{0x4c, 0, 0x81})
		copy(cart.PRG[0x8100:], []byte{0xe8, 0x4c, 0, 0x81})
		for _, base := range []int{0, 0x8000} {
			copy(cart.PRG[base+0x7ffa:], []byte{0, 0x81, 0, 0x80, 0, 0x81})
		}
		result := runTwoFrames(t, cart)
		assert.Equal(t, []int{0, 2, 0x8005, 0x8100, 0x8101}, result.Code)
		assert.True(t, hasStart(result, 0x8005, 0x8000))
	}
}
