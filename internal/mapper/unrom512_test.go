package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// unrom512Board is an UNROM-512 board variant and its PRG latch wiring.
type unrom512Board struct {
	name      string
	battery   byte
	submapper byte
	start     uint16
	conflicts busConflict
}

var unrom512Boards = []unrom512Board{
	{
		name:      "original",
		start:     0x8000,
		conflicts: busConflictAND,
	},
	{
		name:      "flash",
		battery:   1,
		start:     0xc000,
		conflicts: busConflictNone,
	},
	{
		name:      "conflict-free",
		submapper: 1,
		start:     0xc000,
		conflicts: busConflictNone,
	},
	{
		name:      "conflict-free flash",
		submapper: 1,
		battery:   1,
		start:     0xc000,
		conflicts: busConflictNone,
	},
	{
		name:      "conflicts",
		submapper: 2,
		start:     0x8000,
		conflicts: busConflictAND,
	},
	{
		name:      "mirroring",
		submapper: 3,
		start:     0xc000,
		conflicts: busConflictNone,
	},
	{
		name:      "LEDs",
		submapper: 4,
		start:     0xc000,
		conflicts: busConflictNone,
	},
}

func TestUNROM512RegisterRange(t *testing.T) {
	for _, test := range unrom512Boards {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper:  30,
				Battery: test.battery,
				NES2:    &cartridge.NES2Metadata{Submapper: test.submapper},
				PRG:     make([]byte, 0x80000),
			}
			mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, cart)
			assert.NoError(t, err)
			assert.Equal(t, test.conflicts, mem.layout.BusConflicts())
			assert.Equal(t, 32, mem.StateCount())
			assert.Equal(t, -1, mem.Mapping(mem.PowerOn())[4])
			assert.Equal(t, 0x7c000, mem.Mapping(mem.PowerOn())[6])
			assert.Equal(t, 0x7e000, mem.Mapping(mem.PowerOn())[7])
			for _, address := range []uint16{0x7fff, 0x8000, 0xbfff, 0xc000, 0xffff} {
				state, handled := mem.Write(mem.PowerOn(), address, 0xf3)
				assert.Equal(t, address >= test.start, handled)
				if !handled {
					assert.Equal(t, mem.PowerOn(), state)
					continue
				}
				assert.Equal(t, 19*0x4000, mem.Mapping(state)[4])
				assert.Equal(t, 19*0x4000+0x2000, mem.Mapping(state)[5])
				assert.Equal(t, 0x7c000, mem.Mapping(state)[6])
				assert.Equal(t, 0x7e000, mem.Mapping(state)[7])
			}
			_, access := mem.RAM(mem.PowerOn(), 0x6000)
			assert.Equal(t, RAMAccess(0), access)
		})
	}
}

func TestUNROM512BusConflictAndPartialWrites(t *testing.T) {
	mem := newTestMapper(t, 30, 0x80000)
	mem.banks[31].prg[0] = 0xe5
	var banks []int
	for state := range mem.WriteCandidates(mem.PowerOn(), 0xc000, 0xf3) {
		banks = append(banks, mem.Mapping(state)[4]/0x4000)
	}
	assert.Equal(t, []int{1}, banks)
	state, handled := mem.WritePartial(mem.PowerOn(), 0xc000, 1, 5)
	assert.True(t, handled)
	assert.Equal(t, 0x4000, mem.Mapping(state)[4])
	// The fixed window supplies the ROM byte without a caller bank value.
	assert.Equal(t, uint8(0), mem.WriteDepends(mem.Inherit(mem.PowerOn(), 0), 0xc000, 0xff, 0xff))
	assert.Equal(t, uint8(3), mem.WriteDepends(mem.Inherit(mem.PowerOn(), 0), 0x8000, 0xff, 0xff))
}

func TestUNROM512FlashWritesKeepBank(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper:  30,
		Battery: 1,
		PRG:     make([]byte, 0x80000),
	})
	assert.NoError(t, err)
	state, _ := mem.Write(mem.PowerOn(), 0xc000, 7)
	for _, address := range []uint16{0x8000, 0x9555, 0xaaaa, 0xbfff} {
		next, handled := mem.WritePartial(state, address, 0xaa, 0xff)
		assert.False(t, handled)
		assert.Equal(t, state, next)
	}
	state, handled := mem.WritePartial(state, 0xc000, 3, 0x1f)
	assert.True(t, handled)
	assert.Equal(t, 3*0x4000, mem.Mapping(state)[4])
	state, handled = mem.WritePartial(state, 0xc000, 0xe0, 0xe0)
	assert.True(t, handled)
	assert.Equal(t, -1, mem.Mapping(state)[4])
}

func TestUNROM512SizesAndBoards(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0x18000, 0x100000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 30,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	for _, size := range []int{0x8000, 0x10000, 0x20000, 0x40000, 0x80000} {
		mem := newTestMapper(t, 30, size)
		state, handled := mem.Write(mem.PowerOn(), 0xc000, 0xff)
		assert.True(t, handled)
		assert.Equal(t, size-0x4000, mem.Mapping(state)[4])
		assert.Equal(t, size-0x4000, mem.Mapping(state)[6])
	}
	for _, metadata := range []*cartridge.NES2Metadata{{Submapper: 2}, {Submapper: 5}} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper:  30,
			Battery: 1,
			NES2:    metadata,
			PRG:     make([]byte, 0x80000),
		})
		assert.Error(t, err)
	}
}
