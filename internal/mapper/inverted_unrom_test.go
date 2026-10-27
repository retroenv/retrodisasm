package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInvertedUNROMKeepsFirstBankFixed(t *testing.T) {
	for _, size := range []int{0x8000, 0x10000, 0x20000} {
		mem := newTestMapper(t, 180, size)
		powerOn := mem.PowerOn()
		assert.Equal(t, 0, mem.Mapping(powerOn)[4])
		assert.Equal(t, 0x2000, mem.Mapping(powerOn)[5])
		assert.Equal(t, -1, mem.Mapping(powerOn)[6])
		assert.Equal(t, -1, mem.Mapping(powerOn)[7])
		assert.Equal(t, busConflictAND, mem.layout.BusConflicts())
		for bank := range size / 0x4000 {
			state, handled := mem.Write(powerOn, 0x8000, byte(bank)|0xf8)
			assert.True(t, handled)
			assert.Equal(t, 0, mem.Mapping(state)[4])
			assert.Equal(t, bank*0x4000, mem.Mapping(state)[6])
			assert.Equal(t, bank*0x4000+0x2000, mem.Mapping(state)[7])
			origin := uint16(0xc000)
			if bank == 0 {
				origin = 0x8000
			}
			assert.Equal(t, origin, mem.layout.Origin(bank))
		}
		_, access := mem.RAM(powerOn, 0x6000)
		assert.Equal(t, RAMAccess(0), access)
	}
}

func TestInvertedUNROMBusConflictsAndInputs(t *testing.T) {
	mem := newTestMapper(t, 180, 0x20000)
	mem.banks[0].prg[0x100] = 1
	var banks []int
	for state := range mem.WriteCandidates(mem.PowerOn(), 0x8100, 3) {
		banks = append(banks, mem.Mapping(state)[6]/0x4000)
	}
	assert.Equal(t, []int{1}, banks)
	inherited := mem.Inherit(mem.PowerOn(), 0)
	assert.Equal(t, uint8(0), mem.WriteDepends(inherited, 0x8100, 7, 0xff))
	assert.Equal(t, uint8(3), mem.WriteDepends(inherited, 0xc100, 7, 0xff))
	mem.banks[0].prg[0x100] = 0xff
	state, handled := mem.WritePartial(mem.PowerOn(), 0x8100, 5, 7)
	assert.True(t, handled)
	assert.Equal(t, 5*0x4000, mem.Mapping(state)[6])
	state, handled = mem.WritePartial(mem.PowerOn(), 0x8100, 0, 0xf8)
	assert.True(t, handled)
	assert.Equal(t, -1, mem.Mapping(state)[6])
	assert.Equal(t, 0, mem.Mapping(state)[4])
}

func TestInvertedUNROMRejectsUnsupportedBoards(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0x8001, 0x18000, 0x40000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 180,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	_, err := nesLayout(&cartridge.Cartridge{
		Mapper: 180,
		PRG:    make([]byte, 0x10000),
		NES2:   &cartridge.NES2Metadata{Submapper: 1},
	})
	assert.Error(t, err)
}
