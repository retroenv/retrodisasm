package emulation

import (
	"slices"
	"testing"
	"time"

	"github.com/retroenv/nesgoemu/pkg/controller"
	"github.com/retroenv/retrodisasm/internal/mapper"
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
	assert.Equal(t, []int{1, 3, 5, 6, 9, 10}, result.Operands)
}

func TestInputScriptsAreValid(t *testing.T) {
	// The emulator accepts only events in increasing frame order before the
	// last frame. The menu and random scripts press Start only in the menus.
	for i, script := range inputScripts {
		for _, frames := range []uint64{2, 64, 3600} {
			events := script(frames)
			for j, event := range events {
				assert.True(t, event.Frame < frames, i, frames)
				if j > 0 {
					assert.True(t, events[j-1].Frame < event.Frame, i, frames)
				}
				if i > 0 && event.Buttons&controller.Start != 0 {
					assert.True(t, event.Frame < menuFrames, i)
				}
			}
		}
		assert.Equal(t, script(3600), script(3600))
	}
}

func TestMergeResults(t *testing.T) {
	var low, high mapper.Mapping
	low[4], high[4] = 0, 0x2000
	result := mergeResults([]Result{
		{
			Starts:   []Location{{Mapping: high, Address: 0x8000}},
			Code:     []int{2, 4},
			Operands: []int{1, 3},
			Frames:   10,
		},
		{
			Starts:   []Location{{Mapping: low, Address: 0x8000}, {Mapping: high, Address: 0x8000}},
			Code:     []int{0, 2},
			Operands: []int{4, 5},
			Frames:   12,
		},
	})
	assert.Equal(t, []Location{{Mapping: low, Address: 0x8000}, {Mapping: high, Address: 0x8000}}, result.Starts)
	assert.Equal(t, []int{0, 2, 4}, result.Code)
	// The first run executes offset 4 as an opcode.
	assert.Equal(t, []int{1, 3, 5}, result.Operands)
	assert.Equal(t, uint64(12), result.Frames)
}
