package emulation

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestRunRecordsCamericaBankChange(t *testing.T) {
	cart := newCartridge(71, 0x10000, 0)
	copy(cart.PRG[0xc000:], []byte{0xa9, 1, 0x8d, 0, 0xc1, 0x4c, 0, 0x80})
	copy(cart.PRG[0x4000:], []byte{0xe8, 0x4c, 0, 0x80})
	copy(cart.PRG[0xfffa:], []byte{0, 0xc0, 0, 0xc0, 0, 0xc0})
	prg := slices.Clone(cart.PRG)
	result := runTwoFrames(t, cart)
	assert.Equal(t, uint64(2), result.Frames)
	assert.Equal(t, prg, cart.PRG)
	assert.Equal(t, []int{0x4000, 0x4001, 0xc000, 0xc002, 0xc005}, result.Code)
	assert.Equal(t, []mapper.InstructionLocation{
		executedAt(0x4000, 0x8000),
		executedAt(0x4001, 0x8001),
		executedAt(0xc000, 0xc000),
		executedAt(0xc002, 0xc002),
		executedAt(0xc005, 0xc005),
	}, result.Views)
	var entries []Location
	for _, start := range result.Starts {
		if start.Address == 0x8000 {
			entries = append(entries, start)
		}
	}

	assert.Len(t, entries, 1)
	assert.Equal(t, 0x4000, entries[0].Mapping[4])
	assert.Equal(t, 0xc000, entries[0].Mapping[6])
}
