package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMInterruptTargetCopiedByLoop(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa2, 0, 0xbd, 0, 0xe2, 0x95, 0x10, 0xe8, 0xe0, 3, 0xd0, 0xf6,
		0x4c, 0x0c, 0xe0,
	})
	copy(cart.PRG[0xe200:], []byte{0x4c, 0, 0xe3})
	copy(cart.PRG[0xe300:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0x4000:], []byte{0x4c, 0, 0x80})
	copy(cart.PRG[0xfffa:], []byte{0x10, 0, 0, 0xe0, 0, 0xe1})
	cart.PRG[0xe100] = 0x40
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
		return true
	}, 0xe300))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}
