package emulation

import (
	"slices"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRunRecordsStarts(t *testing.T) {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x8000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, []byte{
		0xa9, 0x00, // $8000: lda #0
		0x85, 0x00, // $8002: sta $00
		0x4c, 0x07, 0x80, // $8004: jmp $8007
		0xe8,             // $8007: inx
		0x4c, 0x07, 0x80, // $8008: jmp $8007
	})
	copy(cart.PRG[0x7ffa:], []byte{0x07, 0x80, 0x00, 0x80, 0x07, 0x80})
	prg := slices.Clone(cart.PRG)

	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, prg, cart.PRG)

	starts := make([]uint16, 0, len(result.Starts))
	for _, start := range result.Starts {
		assert.Equal(t, 0, start.Mapping[4])
		starts = append(starts, start.Address)
	}
	// The reset address and the jump target are starts. The instructions
	// that follow other instructions are not, also after a store that does
	// not change the mapping.
	assert.Equal(t, []uint16{0x8000, 0x8007}, starts)
	assert.Equal(t, []int{0, 2, 4, 7, 8}, result.Code)
}
