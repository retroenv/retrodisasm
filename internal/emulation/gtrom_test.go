package emulation

import (
	"testing"
	"time"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRunRecordsGTROMBankChanges(t *testing.T) {
	for _, port := range []uint16{0x5000, 0x7fff} {
		cart := cartridge.New()
		cart.Mapper = 111
		cart.CHR = nil
		cart.PRG = make([]byte, 0x10000)
		copy(cart.PRG, []byte{0xa9, 0xf1, 0x8d, byte(port), byte(port >> 8)})
		copy(cart.PRG[0x8005:], []byte{0x4c, 0, 0x81})
		copy(cart.PRG[0x8100:], []byte{0xe8, 0x4c, 0, 0x81})
		for _, base := range []int{0, 0x8000} {
			copy(cart.PRG[base+0x7ffa:], []byte{0, 0x81, 0, 0x80, 0, 0x81})
		}
		result, err := Run(t.Context(), cart, Options{
			Frames:  2,
			Timeout: time.Minute,
		})
		assert.NoError(t, err)
		assert.Equal(t, []int{0, 2, 0x8005, 0x8100, 0x8101}, result.Code)
		found := false
		for _, start := range result.Starts {
			if start.Address == 0x8005 && start.Mapping[4] == 0x8000 {
				found = true
			}
		}
		assert.True(t, found)
	}
}
