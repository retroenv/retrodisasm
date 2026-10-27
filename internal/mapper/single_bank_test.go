package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestSinglePRGBankMapsBeforeControlWrite(t *testing.T) {
	for _, id := range []uint16{7, 11, 34, 66, 79} {
		mem := newTestMapper(t, id, 0x8000)
		for window := 4; window < 8; window++ {
			want := (window - 4) * 0x2000
			assert.Equal(t, want, mem.Mapping(mem.PowerOn())[window], "mapper %d window %d", id, window)
		}

		assert.Equal(t, uint8(0), mem.layout.ReadRegisters(mem.PowerOn(), 0x8123))
	}
}

func TestMultiplePRGBanksNeedAControlWrite(t *testing.T) {
	for _, id := range []uint16{7, 11, 34, 66, 79} {
		mem := newTestMapper(t, id, 0x10000)
		for window := 4; window < 8; window++ {
			assert.Equal(t, -1, mem.Mapping(mem.PowerOn())[window], "mapper %d window %d", id, window)
		}

		assert.NotEqual(t, uint8(0), mem.layout.ReadRegisters(mem.PowerOn(), 0x8123))
	}
}
