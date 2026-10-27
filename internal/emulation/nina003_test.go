package emulation

import (
	"slices"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRunRecordsNINA003BankChanges(t *testing.T) {
	cart := cartridge.New()
	cart.Mapper = 79
	cart.PRG = make([]byte, 0x10000)
	cart.CHR = make([]byte, 0x10000)
	copy(cart.PRG, []byte{0xa9, 8, 0x8d, 0, 0x41})
	copy(cart.PRG[0x8005:], []byte{0xa9, 0x0f, 0x8d, 0xff, 0x5f, 0xa9, 0, 0x8d, 0, 0x41})
	copy(cart.PRG[0x0f:], []byte{0x4c, 0, 0x81})
	copy(cart.PRG[0x100:], []byte{0xe8, 0x4c, 0, 0x81})
	for _, base := range []int{0, 0x8000} {
		copy(cart.PRG[base+0x7ffa:], []byte{0, 0x81, 0, 0x80, 0, 0x81})
	}
	prg := slices.Clone(cart.PRG)
	chr := slices.Clone(cart.CHR)
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, uint64(2), result.Frames)
	assert.Equal(t, prg, cart.PRG)
	assert.Equal(t, chr, cart.CHR)
	assert.Equal(t, []int{0, 2, 0x0f, 0x100, 0x101, 0x8005, 0x8007, 0x800a, 0x800c}, result.Code)
	starts := make([]uint16, 0, len(result.Starts))
	for _, start := range result.Starts {
		starts = append(starts, start.Address)
		want := 0
		if start.Address == 0x8005 {
			want = 0x8000
		}
		assert.Equal(t, want, start.Mapping[4])
	}
	assert.Equal(t, []uint16{0x8000, 0x800f, 0x8100, 0x8005}, starts)
}
