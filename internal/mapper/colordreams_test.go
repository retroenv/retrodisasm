package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestColorDreamsPRGRegister(t *testing.T) {
	mem := newTestMapper(t, 11, 0x20000)
	assert.Equal(t, 4, mem.StateCount())
	assert.Equal(t, -1, mem.Mapping(mem.PowerOn())[7])
	assert.Len(t, mem.ResolveState(mem.PowerOn(), 0xfffc), 4)
	for bank := range 4 {
		for _, address := range []uint16{0x8000, 0x9abc, 0xffff} {
			state, handled := mem.Write(mem.PowerOn(), address, byte(bank)|0xfc)
			assert.True(t, handled)
			for window := 4; window < 8; window++ {
				assert.Equal(t, bank*0x8000+(window-4)*0x2000, mem.Mapping(state)[window])
			}
			partial, handled := mem.WritePartial(mem.PowerOn(), address, byte(bank), 3)
			assert.True(t, handled)
			assert.Equal(t, state, partial)
			unknown, handled := mem.WritePartial(state, address, 0xfc, 0xfc)
			assert.True(t, handled)
			assert.Equal(t, -1, mem.Mapping(unknown)[4])
		}
	}
	state, handled := mem.Write(mem.Snapshot(), 0x7fff, 3)
	assert.False(t, handled)
	assert.Equal(t, mem.Snapshot(), state)
	_, access := mem.RAM(mem.PowerOn(), 0x6000)
	assert.Equal(t, RAMAccess(0), access)
}

func TestColorDreamsBusConflicts(t *testing.T) {
	for _, test := range []struct {
		metadata *cartridge.NES2Metadata
		banks    []int
	}{
		{banks: []int{3, 1}},
		{
			metadata: &cartridge.NES2Metadata{},
			banks:    []int{3, 1},
		},
		{
			metadata: &cartridge.NES2Metadata{Submapper: 1},
			banks:    []int{3},
		},
		{
			metadata: &cartridge.NES2Metadata{Submapper: 2},
			banks:    []int{1},
		},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 11,
			NES2:   test.metadata,
			PRG:    make([]byte, 0x20000),
		}
		mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, cart)
		assert.NoError(t, err)
		mem.banks[0].prg[0] = 1
		for _, current := range []*Mapper{mem, mem.NewTrace(mem.Snapshot())} {
			var banks []int
			for state := range current.WriteCandidates(current.Snapshot(), 0x8000, 3) {
				banks = append(banks, current.Mapping(state)[4]/0x8000)
			}
			assert.Equal(t, test.banks, banks)
		}
	}
}

func TestColorDreamsRequiredConflictPartialWrite(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 11,
		NES2:   &cartridge.NES2Metadata{Submapper: 2},
		PRG:    make([]byte, 0x20000),
	}
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, cart)
	assert.NoError(t, err)
	mem.banks[0].prg[0] = 1
	inherited := mem.Inherit(mem.Snapshot(), 0)
	assert.Equal(t, uint8(3), mem.WriteDepends(inherited, 0x8000, 3, 0xff))
	assert.Equal(t, uint8(3), mem.WriteDepends(inherited, 0x8000, 0, 0))
	assert.Equal(t, uint8(0), mem.WriteDepends(inherited, 0x8000, 0, 3))
	state, handled := mem.WritePartial(mem.Snapshot(), 0x8000, 1, 1)
	assert.True(t, handled)
	assert.Equal(t, 0x8000, mem.Mapping(state)[4])
	state, handled = mem.WritePartial(mem.PowerOn(), 0x8000, 0, 3)
	assert.True(t, handled)
	assert.Equal(t, 0, mem.Mapping(state)[4])
	for state := range mem.WriteCandidates(mem.PowerOn(), 0x8000, 3) {
		assert.Equal(t, -1, mem.Mapping(state)[4])
	}
}

func TestColorDreamsSizes(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0x18000, 0x40000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 11,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	for _, size := range []int{0x8000, 0x10000, 0x20000} {
		mem := newTestMapper(t, 11, size)
		state, handled := mem.WritePartial(mem.PowerOn(), 0x8000, 3, byte(size/0x8000-1))
		assert.True(t, handled)
		assert.Equal(t, size-0x8000, mem.Mapping(state)[4])
	}
	_, err := nesLayout(&cartridge.Cartridge{
		Mapper: 11,
		NES2:   &cartridge.NES2Metadata{Submapper: 3},
		PRG:    make([]byte, 0x8000),
	})
	assert.Error(t, err)
}
