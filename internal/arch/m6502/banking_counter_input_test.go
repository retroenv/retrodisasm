package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCounterStepRequestsIndexInput(t *testing.T) {
	for _, step := range []byte{0xe8, 0xca, 0xc8, 0x88} {
		for _, ram := range []bool{false, true} {
			cart := counterInputCartridge(step, ram)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.False(t, ex.limited)
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000), "step %02X RAM %v", step, ram)
			if ram {
				inputs := requestedRAMInputs(ex, 0xe100)
				assert.True(t, inputs.contains(0x210))
			}
		}
	}
}

func counterInputCartridge(step byte, ram bool) *cartridge.Cartridge {
	initial := byte(0xff)
	index := byte(0)
	if step == 0xca || step == 0x88 {
		initial = 0
		index = 0xff
	}

	initialize := byte(0xa2)
	loadRAM := byte(0xae)
	loadTable := byte(0xbd)
	if step == 0xc8 || step == 0x88 {
		initialize = 0xa0
		loadRAM = 0xac
		loadTable = 0xb9
	}

	reset := make([]byte, 0, 11)
	helper := bytes.Repeat([]byte{0xea}, 33)
	if ram {
		reset = append(reset, 0xa9, initial, 0x8d, 0x10, 2)
		helper = append(helper, loadRAM, 0x10, 2)
	} else {
		reset = append(reset, initialize, initial)
	}
	reset = append(reset, 0x20, 0, 0xe1, 0x6c, 0x40, 0)
	helper = append(helper, step, loadTable, 0, 0xe3, 0x85, 0x40, loadTable, 1, 0xe3, 0x85, 0x41, 0x60)
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[0xe100:], helper)
	copy(cart.PRG[0xe300+int(index):], []byte{0x80, 0xe4})
	copy(cart.PRG[0xe480:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}
