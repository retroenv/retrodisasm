package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestFunctionCodeBanksKeepInstructionBoundaries(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 71,
		PRG:    make([]byte, 0x20000),
	}
	var reset []byte
	for bank := byte(0); bank < 5; bank++ {
		reset = append(reset, 0xa9, bank, 0x8d, 0, 0xc1, 0xa2, 2, 0x20, 0, 0x80)
		copy(cart.PRG[int(bank)*0x4000:], []byte{0xa9, 0, 0xea, 0xea, 0x60})
	}

	reset = append(reset, 0x60)
	copy(cart.PRG[0x1c000:], reset)
	copy(cart.PRG[0x4000:], []byte{0xa9, 0, 0x8d, 7, 0x20, 0xca, 0xd0, 0xfa, 0x60})
	cart.PRG[0x1d0ca] = 0x60
	copy(cart.PRG[0x1fffc:], []byte{0, 0xc0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	for bank := range 5 {
		assert.True(t, markedEntry(mem, ex, lowerBank(bank*0x4000), 0x8000))
	}

	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return true
	}, 0xd0ca))
}
