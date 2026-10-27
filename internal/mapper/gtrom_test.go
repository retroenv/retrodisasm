package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGTROMRegisterDecoding(t *testing.T) {
	mem := newTestMapper(t, 111, 0x80000)
	for address := range 1 << 16 {
		state, handled := mem.Write(mem.PowerOn(), uint16(address), 3)
		want := address >= 0x5000 && address < 0x6000 || address >= 0x7000 && address < 0x8000
		assert.Equal(t, want, handled, "address %04X", address)
		assert.Equal(t, want, mem.IsRegister(uint16(address)), "address %04X", address)
		if handled {
			assert.Equal(t, 0x18000, mem.Mapping(state)[4])
		}
	}
}

func TestGTROMBankBits(t *testing.T) {
	for _, size := range []int{0x8000, 0x10000, 0x20000, 0x40000, 0x80000} {
		mem := newTestMapper(t, 111, size)
		for value := range 256 {
			state, handled := mem.Write(mem.PowerOn(), 0x7fff, byte(value))
			assert.True(t, handled)
			bank := (value & 15) % (size / 0x8000)
			for window := 4; window < 8; window++ {
				assert.Equal(t, bank*0x8000+(window-4)*0x2000, mem.Mapping(state)[window])
			}
			partial, handled := mem.WritePartial(mem.PowerOn(), 0x5000, byte(value), byte(size/0x8000-1))
			assert.True(t, handled)
			assert.Equal(t, state, partial)
		}
		unknown, handled := mem.WritePartial(mem.PowerOn(), 0x5000, 0xf0, 0xf0)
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

func TestGTROMRejectsUnsupportedLayout(t *testing.T) {
	arch := &mockArchitecture{
		bankWindowSize: 0x2000,
	}
	for _, size := range []int{0, 0x4000, 0x18000, 0x100000} {
		_, err := New(arch, &cartridge.Cartridge{
			Mapper: 111,
			PRG:    make([]byte, size),
		})
		assert.Error(t, err)
	}
	cart := &cartridge.Cartridge{
		Mapper: 111,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x2000),
	}
	_, err := New(arch, cart)
	assert.Error(t, err)
	cart.CHR = nil
	cart.NES2 = &cartridge.NES2Metadata{
		Submapper: 1,
	}
	_, err = New(arch, cart)
	assert.Error(t, err)
}

func TestGTROMLatchReads(t *testing.T) {
	mem := newTestMapper(t, 111, 0x80000)
	assert.True(t, mem.HasLatchReads())
	state, handled := mem.Write(mem.PowerOn(), 0x5000, 3)
	assert.True(t, handled)
	for _, address := range []uint16{0x5000, 0x5fff, 0x7000, 0x7fff} {
		next, read := mem.ReadBankLatch(state, address, 0xffff)
		assert.True(t, read)
		assert.Equal(t, -1, mem.Mapping(next)[4])
		assert.Equal(t, uint8(0), next.Inherited())
	}
	for _, address := range []uint16{0x0000, 0x4fff, 0x6000, 0x6fff, 0x8000, 0xffff} {
		next, read := mem.ReadBankLatch(state, address, 0xffff)
		assert.False(t, read)
		assert.Equal(t, state, next)
	}
	_, possible := mem.ReadBankLatch(state, 0, 0)
	assert.True(t, possible)
	_, possible = mem.ReadBankLatch(state, 0x8000, 0x8000)
	assert.False(t, possible)
	fixed := newTestMapper(t, 111, 0x8000)
	next, read := fixed.ReadBankLatch(fixed.PowerOn(), 0x5000, 0xffff)
	assert.True(t, read)
	assert.Equal(t, 0, fixed.Mapping(next)[4])
	other := newTestMapper(t, 7, 0x10000)
	assert.False(t, other.HasLatchReads())
	next, read = other.ReadBankLatch(other.PowerOn(), 0x5000, 0xffff)
	assert.False(t, read)
	assert.Equal(t, other.PowerOn(), next)
}
