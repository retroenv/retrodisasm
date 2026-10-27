package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestNINA003RegisterDecoding(t *testing.T) {
	mem := newTestMapper(t, 79, 0x10000)
	for address := range 1 << 16 {
		state, handled := mem.Write(mem.PowerOn(), uint16(address), 8)
		want := address&0xe100 == 0x4100
		assert.Equal(t, want, handled, "address %04X", address)
		assert.Equal(t, want, mem.IsRegister(uint16(address)), "address %04X", address)
		if handled {
			assert.Equal(t, 0x8000, mem.Mapping(state)[4])
		}
	}
}

func TestNINA003BankBits(t *testing.T) {
	for _, size := range []int{0x8000, 0x10000} {
		mem := newTestMapper(t, 79, size)
		for value := range 256 {
			state, handled := mem.Write(mem.PowerOn(), 0x5fff, byte(value))
			assert.True(t, handled)
			bank := (value >> 3 & 1) % (size / 0x8000)
			for window := 4; window < 8; window++ {
				assert.Equal(t, bank*0x8000+(window-4)*0x2000, mem.Mapping(state)[window])
			}

			partial, handled := mem.WritePartial(mem.PowerOn(), 0x4100, byte(value), 8)
			assert.True(t, handled)
			assert.Equal(t, state, partial)
		}
		unknown, handled := mem.WritePartial(mem.PowerOn(), 0x4300, 7, 7)
		assert.True(t, handled)
		want := -1
		if size == 0x8000 {
			want = 0
		}
		assert.Equal(t, want, mem.Mapping(unknown)[4])
		_, access := mem.RAM(mem.PowerOn(), 0x6000)
		assert.Equal(t, RAMAccess(0), access)
	}
}

func TestNINA003RejectsUnsupportedLayout(t *testing.T) {
	for _, size := range []int{0, 0x4000, 0xc000, 0x20000} {
		_, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
			Mapper: 79,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	cart := &cartridge.Cartridge{
		Mapper: 79,
		PRG:    make([]byte, 0x10000),
		NES2: &cartridge.NES2Metadata{
			Submapper: 1,
		},
	}
	_, err := New(&mockArchitecture{bankWindowSize: 0x2000}, cart)
	assert.Error(t, err)
}
