package emulation

import (
	"slices"
	"testing"
	"time"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRunRecordsCamericaBankChange(t *testing.T) {
	cart := cartridge.New()
	cart.Mapper = 71
	cart.CHR = nil
	cart.PRG = make([]byte, 0x10000)
	copy(cart.PRG[0xc000:], []byte{0xa9, 1, 0x8d, 0, 0xc1, 0x4c, 0, 0x80})
	copy(cart.PRG[0x4000:], []byte{0xe8, 0x4c, 0, 0x80})
	copy(cart.PRG[0xfffa:], []byte{0, 0xc0, 0, 0xc0, 0, 0xc0})
	prg := slices.Clone(cart.PRG)
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, uint64(2), result.Frames)
	assert.Equal(t, prg, cart.PRG)
	assert.Equal(t, []int{0x4000, 0x4001, 0xc000, 0xc002, 0xc005}, result.Code)
	assert.Equal(t, []mapper.InstructionLocation{
		{ROMOffset: 0x4000, Address: 0x8000},
		{ROMOffset: 0x4001, Address: 0x8001},
		{ROMOffset: 0xc000, Address: 0xc000},
		{ROMOffset: 0xc002, Address: 0xc002},
		{ROMOffset: 0xc005, Address: 0xc005},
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
