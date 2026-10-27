package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCamericaBankWritesKeepLastBankFixed(t *testing.T) {
	for _, size := range []int{0x8000, 0x10000, 0x20000, 0x40000} {
		mem := newTestMapper(t, 71, size)
		powerOn := mem.PowerOn()
		assert.Equal(t, -1, mem.Mapping(powerOn)[4])
		assert.Equal(t, size-0x4000, mem.Mapping(powerOn)[6])
		assert.Equal(t, busConflictNone, mem.layout.BusConflicts())
		for _, address := range []uint16{0xc000, 0xdfff, 0xe000, 0xffff} {
			for bank := range size / 0x4000 {
				state, handled := mem.Write(powerOn, address, byte(bank)|0xf0)
				assert.True(t, handled)
				assert.Equal(t, bank*0x4000, mem.Mapping(state)[4])
				assert.Equal(t, bank*0x4000+0x2000, mem.Mapping(state)[5])
				assert.Equal(t, size-0x4000, mem.Mapping(state)[6])
				assert.Equal(t, size-0x2000, mem.Mapping(state)[7])
			}
		}

		for _, address := range []uint16{0x6000, 0x8000, 0x9000, 0x9fff, 0xbfff} {
			state, handled := mem.Write(powerOn, address, 1)
			assert.False(t, handled)
			assert.Equal(t, powerOn, state)
		}

		_, access := mem.RAM(powerOn, 0x6000)
		assert.Equal(t, RAMAccess(0), access)
	}
}

func TestCamericaHasNoBusConflicts(t *testing.T) {
	mem := newTestMapper(t, 71, 0x40000)
	mem.banks[len(mem.banks)-1].prg[0] = 0
	var banks []int
	for state := range mem.WriteCandidates(mem.PowerOn(), 0xc000, 7) {
		banks = append(banks, mem.Mapping(state)[4]/0x4000)
	}

	assert.Equal(t, []int{7}, banks)
	assert.Equal(t, uint8(0), mem.WriteDepends(mem.Inherit(mem.PowerOn(), 0), 0xc000, 7, 0xff))
	state, handled := mem.WritePartial(mem.PowerOn(), 0xc000, 5, 0x0f)
	assert.True(t, handled)
	assert.Equal(t, 5*0x4000, mem.Mapping(state)[4])
	state, handled = mem.WritePartial(mem.PowerOn(), 0xc000, 0, 0xf0)
	assert.True(t, handled)
	assert.Equal(t, -1, mem.Mapping(state)[4])
	assert.Equal(t, 0x3c000, mem.Mapping(state)[6])
}

func TestCamericaFireHawkBoard(t *testing.T) {
	layout, err := nesLayout(&cartridge.Cartridge{
		Mapper: 71,
		PRG:    make([]byte, 0x20000),
		NES2: &cartridge.NES2Metadata{
			Submapper: 1,
		},
	})
	assert.NoError(t, err)
	state, handled := layout.WritePartial(layout.PowerOn(), 0xc000, 5, 7)
	assert.True(t, handled)
	assert.Equal(t, 5*0x4000, layout.Windows(state)[0].romOffset)
}

func TestCamericaRejectsUnsupportedBoards(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0x8001, 0x18000, 0x80000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 71,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}

	for _, test := range []struct {
		size      int
		submapper byte
	}{
		{
			size:      0x40000,
			submapper: 1,
		},
		{
			size:      0x20000,
			submapper: 2,
		},
	} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 71,
			PRG:    make([]byte, test.size),
			NES2: &cartridge.NES2Metadata{
				Submapper: test.submapper,
			},
		})
		assert.Error(t, err)
	}
}
