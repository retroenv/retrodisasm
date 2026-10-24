package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestPlausibleCodeStopsAtInlineDispatcher(t *testing.T) {
	for _, test := range []struct {
		name   string
		helper []byte
		want   bool
	}{
		{name: "return address removed", helper: []byte{0x68, 0x85, 0x0c, 0x68, 0x85, 0x0d, 0x6c, 0x0c, 0}, want: true},
		{name: "saved status", helper: []byte{0x08, 0x28, 0x68, 0x68, 0x6c, 0x0c, 0}, want: true},
		{name: "plain indirect jump", helper: []byte{0x6c, 0x0c, 0}},
		{name: "balanced stack", helper: []byte{0x48, 0x48, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "one return byte", helper: []byte{0x68, 0x6c, 0x0c, 0}},
		{name: "status restore", helper: []byte{0x28, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "stack replaced", helper: []byte{0x9a, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "branch", helper: []byte{0xd0, 2, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "nested call", helper: []byte{0x20, 0, 0xe2, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "direct jump", helper: []byte{0x68, 0x68, 0x4c, 0, 0xe2}},
		{name: "return", helper: []byte{0x60}},
		{name: "invalid helper", helper: []byte{0x02, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "bank write", helper: []byte{0x8d, 0, 0xa0, 0x68, 0x68, 0x6c, 0x0c, 0}},
		{name: "too long", helper: append(bytes.Repeat([]byte{0xea}, jumpEngineMaxContextSize), 0x68, 0x68, 0x6c, 0x0c, 0)},
		{name: "last valid size", helper: append(bytes.Repeat([]byte{0xea}, jumpEngineMaxContextSize-6), 0x68, 0x68, 0x6c, 0x0c, 0), want: true},
		{name: "size limit", helper: append(bytes.Repeat([]byte{0xea}, jumpEngineMaxContextSize-5), 0x68, 0x68, 0x6c, 0x0c, 0)},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x02})
			copy(cart.PRG[0xe100:], test.helper)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Equal(t, test.want, ex.plausibleCode(mem.PowerOn(), 0xe000))
		})
	}
}

func TestInlineDispatcherRejectsTruncatedHelper(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xfff6:], []byte{0x68, 0x68, 0x6c, 0x0c})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	assert.False(t, ex.inlineJumpDispatcher(mem.PowerOn(), 0xfff6))
	assert.False(t, ex.inlineJumpDispatcher(mem.PowerOn(), 0xffff))
}

func TestPlausibleDispatcherAfterCallUsesFixedBank(t *testing.T) {
	for _, fixed := range []bool{true, false} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		address := uint16(0xe100)
		physical := 0xe100
		if !fixed {
			address = 0x8100
			physical = 0x100
		}
		copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe2, 0x20, byte(address), byte(address >> 8), 0x02})
		copy(cart.PRG[physical:], []byte{0x68, 0x68, 0x6c, 0x0c, 0})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		state, handled := mem.Write(mem.PowerOn(), 0xa000, 0)
		assert.True(t, handled)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		assert.Equal(t, fixed, ex.plausibleCode(state, 0xe000))
	}
}
