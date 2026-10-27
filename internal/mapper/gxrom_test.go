package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGxROMRegisterBits(t *testing.T) {
	mem := newTestMapper(t, 66, 0x20000)
	assert.Equal(t, 4, mem.StateCount())
	assert.Equal(t, -1, mem.Mapping(mem.PowerOn())[7])
	assert.Len(t, mem.ResolveState(mem.PowerOn(), 0xfffc), 4)
	for bank := range 4 {
		value := byte(bank<<4) | 0xcf
		for _, address := range []uint16{0x8000, 0x9abc, 0xffff} {
			state, handled := mem.Write(mem.PowerOn(), address, value)
			assert.True(t, handled)
			for window := 4; window < 8; window++ {
				assert.Equal(t, bank*0x8000+(window-4)*0x2000, mem.Mapping(state)[window])
			}
			partial, handled := mem.WritePartial(mem.PowerOn(), address, value, 0x30)
			assert.True(t, handled)
			assert.Equal(t, state, partial)
			unknown, handled := mem.WritePartial(state, address, value, 0x0f)
			assert.True(t, handled)
			assert.Equal(t, -1, mem.Mapping(unknown)[4])
		}
	}
	state, handled := mem.Write(mem.Snapshot(), 0x7fff, 0x30)
	assert.False(t, handled)
	assert.Equal(t, mem.Snapshot(), state)
}

func TestGxROMBusConflicts(t *testing.T) {
	mem := newTestMapper(t, 66, 0x20000)
	mem.banks[0].prg[0] = 0x10
	var banks []int
	for state := range mem.WriteCandidates(mem.Snapshot(), 0x8000, 0x30) {
		banks = append(banks, mem.Mapping(state)[4]/0x8000)
	}
	assert.Equal(t, []int{3, 1}, banks)
}

func TestGxROMSizes(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0x18000, 0x40000} {
		_, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
			Mapper: 66,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	for _, size := range []int{0x8000, 0x10000, 0x20000} {
		mem := newTestMapper(t, 66, size)
		state, handled := mem.WritePartial(mem.PowerOn(), 0x8000, 0x30, byte(size/0x8000-1)<<4)
		assert.True(t, handled)
		assert.Equal(t, size-0x8000, mem.Mapping(state)[4])
	}
}
