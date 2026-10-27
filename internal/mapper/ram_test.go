package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMPermissions(t *testing.T) {
	mem := &Mapper{
		layout:  mmc3{size: 0x8000},
		ramSize: 0x2000,
	}
	state := mem.PowerOn()
	for _, address := range []uint16{0x0234, 0x0a34, 0x1234, 0x1a34} {
		offset, access := mem.RAM(state, address)
		assert.Equal(t, uint16(0x234), offset)
		assert.Equal(t, RAMRead|RAMWrite, access)
	}
	_, access := mem.RAM(state, 0x6038)
	assert.Equal(t, RAMUnknown, access)
	for _, test := range []struct {
		value byte
		want  RAMAccess
	}{
		{value: 0},
		{value: 0x40},
		{
			value: 0x80,
			want:  RAMRead | RAMWrite,
		},
		{
			value: 0xc0,
			want:  RAMRead,
		},
	} {
		state, handled := mem.Write(state, 0xbfff, test.value)
		assert.True(t, handled)
		offset, access := mem.RAM(state, 0x6038)
		assert.Equal(t, uint16(0x838), offset)
		assert.Equal(t, test.want, access)
		_, access = mem.RAM(mem.Inherit(state, 0), 0x6038)
		assert.Equal(t, test.want, access)
	}
	state, handled := mem.WritePartial(state, 0xa001, 0x80, 0x80)
	assert.True(t, handled)
	_, access = mem.RAM(state, 0x6038)
	assert.Equal(t, RAMUnknown, access)
	for _, address := range []uint16{0x2000, 0x4000, 0x5fff, 0x8000} {
		_, access := mem.RAM(state, address)
		assert.Equal(t, RAMAccess(0), access)
	}
}

func TestMMC1RAMEnableDoesNotChangePRGBank(t *testing.T) {
	mem := &Mapper{
		layout:  mmc1{size: 0x20000},
		ramSize: 0x2000,
	}
	for _, value := range []byte{2, 0x12} {
		state := mem.PowerOn()
		for bit := range 5 {
			var handled bool
			state, handled = mem.Write(state, 0xe000, (value>>bit)&1)
			assert.True(t, handled)
		}
		assert.Equal(t, byte(2), state.registers[mmc1PRG])
		_, access := mem.RAM(state, 0x6038)
		want := RAMRead | RAMWrite
		if value&0x10 != 0 {
			want = 0
		}
		assert.Equal(t, want, access)
	}
}

func TestSNROMRAMEnableUsesCHRRegisters(t *testing.T) {
	mem := &Mapper{
		layout: mmc1{
			size:  0x20000,
			snrom: true,
		},
		ramSize: 0x2000,
	}
	state := mem.PowerOn()
	write := func(address uint16, value byte) {
		for bit := range 5 {
			var handled bool
			state, handled = mem.Write(state, address, (value>>bit)&1)
			assert.True(t, handled)
		}
	}
	check := func(want RAMAccess) {
		_, access := mem.RAM(state, 0x6038)
		assert.Equal(t, want, access)
	}
	check(RAMUnknown)
	write(0x8000, 0x0c)
	write(0xa000, 0)
	check(RAMRead | RAMWrite)
	write(0xa000, 0x10)
	check(0)
	write(0x8000, 0x1c)
	check(RAMUnknown)
	write(0xc000, 0x10)
	check(0)
	write(0xa000, 0)
	check(RAMUnknown)
	write(0xc000, 0)
	check(RAMRead | RAMWrite)
	write(0xe000, 0x10)
	check(0)
}

func TestCartridgeRAMSize(t *testing.T) {
	for _, test := range []struct {
		name string
		cart cartridge.Cartridge
		want uint16
	}{
		{
			name: "legacy MMC3",
			cart: cartridge.Cartridge{Mapper: 4},
			want: 0x2000,
		},
		{
			name: "explicit RAM",
			cart: cartridge.Cartridge{
				Mapper: 9,
				RAM:    1,
			},
			want: 0x2000,
		},
		{
			name: "no RAM",
			cart: cartridge.Cartridge{
				Mapper: 4,
				NES2:   &cartridge.NES2Metadata{},
			},
		},
		{
			name: "large RAM",
			cart: cartridge.Cartridge{
				Mapper: 1,
				RAM:    2,
			},
		},
		{
			name: "unsupported board",
			cart: cartridge.Cartridge{
				Mapper: 4,
				NES2:   &cartridge.NES2Metadata{Submapper: 1},
			},
		},
		{
			name: "GxROM",
			cart: cartridge.Cartridge{
				Mapper: 66,
				RAM:    1,
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, cartridgeRAMSize(&test.cart))
		})
	}
}

func TestCartridgeRAMMirrors(t *testing.T) {
	mem := &Mapper{
		layout: mmc2{
			size:     0x8000,
			bankSize: 0x2000,
		},
		ramSize: 0x800,
	}
	for _, address := range []uint16{0x6038, 0x6838, 0x7038, 0x7838} {
		offset, access := mem.RAM(mem.PowerOn(), address)
		assert.Equal(t, uint16(0x838), offset)
		assert.Equal(t, RAMRead|RAMWrite, access)
	}
}
