package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestQuattroBlockAndPageRegisters(t *testing.T) {
	const bankSize = 0x4000
	mem := newTestMapper(t, 232, 0x40000)
	for block := range 4 {
		for page := range 4 {
			state, handled := mem.Write(mem.PowerOn(), 0x8000, byte(block<<3)|0xe7)
			assert.True(t, handled)
			state, handled = mem.Write(state, 0xc000, byte(page)|0xfc)
			assert.True(t, handled)
			assert.Equal(t, (block*4+page)*bankSize, mem.Mapping(state)[4])
			assert.Equal(t, (block*4+3)*bankSize, mem.Mapping(state)[6])
			assert.Equal(t, busConflictNone, mem.layout.BusConflicts())
		}
	}
}

func TestQuattroUnknownAndPartialRegisters(t *testing.T) {
	mem := newTestMapper(t, 232, 0x40000)
	initial := mem.PowerOn()
	assert.Equal(t, -1, mem.Mapping(initial)[4])
	assert.Equal(t, -1, mem.Mapping(initial)[6])
	state, handled := mem.WritePartial(initial, 0xbfff, 0x10, 0x18)
	assert.True(t, handled)
	assert.Equal(t, -1, mem.Mapping(state)[4])
	assert.Equal(t, 0x2c000, mem.Mapping(state)[6])
	state, handled = mem.WritePartial(state, 0xffff, 1, 3)
	assert.True(t, handled)
	assert.Equal(t, 0x24000, mem.Mapping(state)[4])
	state, handled = mem.WritePartial(state, 0xc000, 0, 1)
	assert.True(t, handled)
	assert.Equal(t, -1, mem.Mapping(state)[4])
	assert.Equal(t, 0x2c000, mem.Mapping(state)[6])
	assert.Len(t, mem.ResolveState(state, 0x8000), 4)
	assert.Equal(t, []Snapshot{state}, mem.ResolveState(state, 0xc000))
	assert.Len(t, mem.ResolveState(initial, 0xc000), 4)
	assert.Len(t, mem.ResolveState(initial, 0x8000), 16)
	_, access := mem.RAM(state, 0x6000)
	assert.Equal(t, RAMAccess(0), access)
}

func TestQuattroRegisterDependencies(t *testing.T) {
	mem := newTestMapper(t, 232, 0x40000)
	state := mem.layout.Seed(9)
	inherited := mem.Inherit(state, 0)
	assert.Equal(t, uint8(3), mem.Depends(inherited, 0x8000))
	assert.Equal(t, uint8(1), mem.Depends(inherited, 0xc000))
	assert.Equal(t, uint8(0), mem.WriteDepends(inherited, 0x8000, 0x18, 0xff))
	assert.Equal(t, uint8(0), mem.WriteDepends(inherited, 0xffff, 3, 0xff))
	for _, address := range []uint16{0, 0x6000, 0x7fff} {
		after, handled := mem.Write(state, address, 0)
		assert.False(t, handled)
		assert.Equal(t, state, after)
	}
	for _, address := range []uint16{0x8000, 0x9fff, 0xbfff} {
		after, handled := mem.Write(state, address, 8)
		assert.True(t, handled)
		assert.Equal(t, 0x14000, mem.Mapping(after)[4])
		assert.Equal(t, 0x1c000, mem.Mapping(after)[6])
	}
	for _, address := range []uint16{0xc000, 0xdfff, 0xffff} {
		after, handled := mem.Write(state, address, 2)
		assert.True(t, handled)
		assert.Equal(t, 0x28000, mem.Mapping(after)[4])
		assert.Equal(t, 0x2c000, mem.Mapping(after)[6])
	}
}

func TestQuattroAladdinOuterBits(t *testing.T) {
	layout, err := nesLayout(&cartridge.Cartridge{
		Mapper: 232,
		PRG:    make([]byte, 0x40000),
		NES2: &cartridge.NES2Metadata{
			Submapper: 1,
		},
	})
	assert.NoError(t, err)
	for block, value := range []byte{0, 0x10, 8, 0x18} {
		state, handled := layout.WritePartial(layout.PowerOn(), 0x8000, value, 0x18)
		assert.True(t, handled)
		assert.Equal(t, block*0x10000+0xc000, layout.Windows(state)[0].romOffset)
	}
}

func TestQuattroMirrorsSmallerROMs(t *testing.T) {
	for _, size := range []int{0x10000, 0x20000, 0x40000} {
		mem := newTestMapper(t, 232, size)
		assert.Equal(t, size/0x4000, mem.layout.SeedCount())
		for index := range mem.layout.SeedCount() {
			state := mem.layout.Seed(index)
			assert.Equal(t, index*0x4000, mem.Mapping(state)[4])
		}
		state, handled := mem.Write(mem.PowerOn(), 0x8000, 0xff)
		assert.True(t, handled)
		state, handled = mem.Write(state, 0xc000, 0xff)
		assert.True(t, handled)
		assert.Equal(t, size-0x4000, mem.Mapping(state)[4])
		assert.Equal(t, size-0x4000, mem.Mapping(state)[6])
	}
}

func TestQuattroRejectsUnsupportedBoards(t *testing.T) {
	for _, size := range []int{0, 0x8000, 0x10001, 0x18000, 0x80000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 232,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	_, err := nesLayout(&cartridge.Cartridge{
		Mapper: 232,
		PRG:    make([]byte, 0x40000),
		NES2: &cartridge.NES2Metadata{
			Submapper: 2,
		},
	})
	assert.Error(t, err)
}
