package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestNSFPlayerLayout(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 31,
		PRG:    make([]byte, 0x8000),
	})
	assert.NoError(t, err)
	assert.Equal(t, 1, mem.StateCount())
	mapping := mem.Mapping(mem.Snapshot())
	assert.Equal(t, Mapping{-1, -1, -1, -1, 0, 0x2000, 0x4000, 0x6000}, mapping)
	assert.False(t, mem.IsRegister(0x5ff8))
}

func TestNSFPlayerRejectsPRGSize(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0x10000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 31,
			PRG:    make([]byte, size),
		})
		assert.ErrorContains(t, err, "unsupported mapper 31 PRG size")
	}
}

func TestNSFPlayerExpansionRegisters(t *testing.T) {
	for _, test := range []struct {
		address uint16
		want    bool
	}{
		{0x4020, false},
		{0x5ff7, false},
		{0x5ff8, true},
		{0x5fff, true},
		{0x6000, false},
	} {
		assert.Equal(t, test.want, HasExpansionRegister(31, test.address), "address %04X", test.address)
	}
}
