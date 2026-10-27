package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestComputedMapperResultDoesNotRequireCalleeInputs(t *testing.T) {
	for _, opcode := range []byte{0xe8, 0xca, 0xc8, 0x88, 0x0a, 0x4a} {
		for _, ram := range []bool{false, true} {
			cart := computedCallCartridge(opcode, ram)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x8000), 0x8000), "opcode %02X RAM %t", opcode, ram)
			assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000), "opcode %02X RAM %t", opcode, ram)
			cpu := cpuDependency(entryA) | cpuDependency(entryX) | cpuDependency(entryY)
			assert.Equal(t, dependency(0), ex.needs[0xe100]&cpu)
			inputs := requestedRAMInputs(ex, 0xe100)
			assert.False(t, inputs.contains(0x210))
		}
	}
}

func TestComputedComparisonRequestsInputsForReturnedFlags(t *testing.T) {
	cart := computedCallCartridge(0x0a, false)
	cart.PRG[0xe005] = 0x90
	copy(cart.PRG[0xe122:], []byte{0xc9, 4, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x8000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
	assert.True(t, ex.needs[0xe100]&cpuDependency(entryA) != 0)
}

func computedCallCartridge(opcode byte, ram bool) *cartridge.Cartridge {
	initial, transfer, load, store := computedCallInstructions(opcode)
	reset := []byte{0xa9, initial}
	helper := bytes.Repeat([]byte{0xea}, 33)
	if ram {
		reset = append(reset, 0x8d, 0x10, 2)
		helper = append(helper, load, 0x10, 2)
	} else if transfer != 0 {
		reset = append(reset, transfer)
	}
	reset = append(reset, 0x20, 0, 0xe1)
	shift := opcode == 0x0a || opcode == 0x4a
	if shift {
		reset = append(reset, 0xb0, 6)
	}
	reset = append(reset, store, 0, 0xa0, 0x4c, 0, 0x80)
	if shift {
		reset = append(reset, 0xa9, 0, 0x8d, 0, 0xa0, 0x4c, 0, 0x80)
	}
	helper = append(helper, opcode, 0x60)
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 8 {
		cart.PRG[bank*0x2000] = 0x60
	}
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[0xe100:], helper)
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}

func computedCallInstructions(opcode byte) (initial, transfer, load, store byte) {
	initial = 3
	transfer = 0xaa
	load = 0xae
	store = 0x8e
	switch opcode {
	case 0xca, 0x88:
		initial = 5
	case 0x0a:
		initial = 2
	case 0x4a:
		initial = 8
	}

	switch opcode {
	case 0xc8, 0x88:
		return initial, 0xa8, 0xac, 0x8c
	case 0x0a, 0x4a:
		return initial, 0, 0xad, 0x8d
	default:
		return initial, transfer, load, store
	}
}
