package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestBNROMBankSelection(t *testing.T) {
	for _, size := range []int{0x8000, 0x20000, 0x80000, 0x800000} {
		mem := newTestMapper(t, 34, size)
		count := size / 0x8000
		assert.Equal(t, count, mem.StateCount())
		assert.Len(t, mem.ResolveState(mem.PowerOn(), 0xfffc), count)
		for bank := range count {
			state, handled := mem.layout.WritePartial(mem.PowerOn(), 0xffff, byte(bank), byte(count-1))
			assert.True(t, handled)
			for window := 4; window < 8; window++ {
				assert.Equal(t, bank*0x8000+(window-4)*0x2000, mem.Mapping(state)[window])
			}
		}
		_, handled := mem.Write(mem.Snapshot(), 0x7ffd, 1)
		assert.False(t, handled)
		_, access := mem.RAM(mem.PowerOn(), 0x6000)
		assert.Equal(t, RAMAccess(0), access)
	}
}

func TestBNROMConflictUsesOldBank(t *testing.T) {
	mem := newTestMapper(t, 34, 0x20000)
	mem.banks[0].prg[0] = 1
	mem.banks[1].prg[0] = 2
	state := mem.Snapshot()
	for _, want := range []int{0x8000, 0x10000, 0} {
		states := 0
		for next := range mem.WriteCandidates(state, 0x8000, 3) {
			states++
			assert.Equal(t, want, mem.Mapping(next)[4])
			state = next
		}
		assert.Equal(t, 1, states)
	}
	assert.Equal(t, uint8(3), mem.WriteDepends(mem.Inherit(state, 0), 0x8000, 3, 0xff))
}

func TestNINARegisterSelectionAndRAM(t *testing.T) {
	for _, metadata := range []*cartridge.NES2Metadata{
		nil,
		{
			Submapper: 1,
		},
		{
			Submapper: 2,
		},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 34,
			PRG:    make([]byte, 0x10000),
			CHR:    make([]byte, 0x10000),
			NES2:   metadata,
		}
		if metadata != nil {
			metadata.RAMSizes.PRGVolatile = 0x2000
		}
		mem, err := New(&mockArchitecture{
			bankWindowSize: 0x2000,
		}, cart)
		assert.NoError(t, err)
		nina := metadata == nil || metadata.Submapper == 1
		assert.Equal(t, nina, mem.IsRegister(0x7ffd))
		assert.Equal(t, !nina, mem.IsRegister(0x8000))
		_, access := mem.RAM(mem.PowerOn(), 0x7ffd)
		if nina {
			assert.Equal(t, RAMRead|RAMWrite, access)
			state, handled := mem.WritePartial(mem.PowerOn(), 0x7ffd, 0x81, 1)
			assert.True(t, handled)
			assert.Equal(t, 0x8000, mem.Mapping(state)[4])
			for _, address := range []uint16{0x6000, 0x7ffc, 0x7ffe, 0x7fff, 0xffff} {
				next, handled := mem.Write(state, address, 0)
				assert.False(t, handled)
				assert.Equal(t, state, next)
			}
		} else {
			assert.Equal(t, RAMAccess(0), access)
		}
	}
}

func TestMapper34VariantsAndSizes(t *testing.T) {
	for _, chr := range []int{0, 0x2000, 0x4000} {
		layout, err := nesLayout(&cartridge.Cartridge{
			Mapper: 34,
			PRG:    make([]byte, 0x10000),
			CHR:    make([]byte, chr),
		})
		assert.NoError(t, err)
		_, nina := layout.Write(layout.Seed(0), 0x7ffd, 1)
		assert.Equal(t, chr > 0x2000, nina)
	}
	for _, size := range []int{0, 0x4000, 0x18000, 0x808000} {
		_, err := nesLayout(&cartridge.Cartridge{
			Mapper: 34,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	_, err := nesLayout(&cartridge.Cartridge{
		Mapper: 34,
		PRG:    make([]byte, 0x10000),
		NES2: &cartridge.NES2Metadata{
			Submapper: 3,
		},
	})
	assert.Error(t, err)
}
