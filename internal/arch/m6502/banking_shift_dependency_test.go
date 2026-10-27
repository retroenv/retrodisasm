package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestShiftMapperWriteRequestsCallerRAM(t *testing.T) {
	for _, test := range []struct {
		opcode byte
		input  byte
	}{
		{
			opcode: 0x0a,
			input:  1,
		},
		{
			opcode: 0x4a,
			input:  4,
		},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		for bank := range 8 {
			cart.PRG[bank*0x2000] = 0x60
		}
		copy(cart.PRG[0xe000:], []byte{0xa9, test.input, 0x85, 0x10, 0x20, 0, 0xe1, 0x4c, 0, 0x80})
		for index := range 33 {
			cart.PRG[0xe100+index] = 0xea
		}
		copy(cart.PRG[0xe121:], []byte{0xa5, 0x10, test.opcode, 0x8d, 0, 0xa0, 0x60})
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
	}
}
