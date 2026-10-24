package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreRAMChangedByInterrupt(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// NMI changes $10. The loop counts iterations while it waits for NMI.
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x10,
		0xa9, 0x80, 0x8d, 0, 0x20,
		0xa9, 0, 0xa2, 0,
		0xe8, 0xc5, 0x10, 0xf0, 0xfb,
		0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
	})
	copy(cart.PRG[0xe100:], []byte{0xe6, 0x10, 0x40})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffa:], []byte{0, 0xe1, 0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}

func TestExploreRAMLoadChangedByInterrupt(t *testing.T) {
	for _, opcode := range []byte{0xa5, 0xa6, 0xa4, 0x24} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{
			0xa9, 0, 0x85, 0x10, 0xa9, 0x80, 0x8d, 0, 0x20,
			opcode, 0x10, 0xf0, 0xfc,
			0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
		})
		copy(cart.PRG[0xe100:], []byte{0xe6, 0x10, 0x40})
		cart.PRG[0x4000] = 0x60
		copy(cart.PRG[0xfffa:], []byte{0, 0xe1, 0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000), "opcode %02x", opcode)
	}
}

func TestRAMBankHelperTailJump(t *testing.T) {
	for _, jump := range [][]byte{{0x4c, 0, 0x80}, {0x6c, 0x20, 0}} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{
			0xa9, 2, 0x85, 0x10,
			0xa9, 0, 0x85, 0x20, 0xa9, 0x80, 0x85, 0x21,
			0x20, 0, 0xe1, 0x40,
		})
		copy(cart.PRG[0xe100:], append([]byte{0xa5, 0x10, 0x8d, 0, 0xa0}, jump...))
		cart.PRG[0x2000] = 0x60
		cart.PRG[0x4000] = 0x60
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0x2000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
	}
}

func TestPollingLoopKeepsOrdinaryValues(t *testing.T) {
	for _, test := range []struct {
		name string
		body []byte
		keep bool
	}{
		{name: "zero page", body: []byte{0xe8, 0xc5, 0x10}},
		{name: "mirror", body: []byte{0xec, 0x10, 8}},
		{name: "register compare", body: []byte{0xc0, 3}, keep: true},
		{name: "rom compare", body: []byte{0xcd, 0x10, 0x80}, keep: true},
		{name: "counter write", body: []byte{0xe6, 0x10, 0xc5, 0x10}, keep: true},
		{name: "call", body: []byte{0x20, 0, 0xe2, 0xc5, 0x10}, keep: true},
		{name: "jump", body: []byte{0x4c, 0, 0xe2, 0xc5, 0x10}, keep: true},
		{name: "return", body: []byte{0x60, 0xc5, 0x10}, keep: true},
		{name: "unofficial", body: []byte{0x1a, 0xc5, 0x10}, keep: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], test.body)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			loc := flowLocation{
				context: rootContext,
				state:   ex.mem.PowerOn(),
				pc:      0xe000 + uint16(len(test.body)),
			}
			var regs registers
			regs.ram.write(0x10, fullyKnown(3))
			regs.ram.write(0x20, fullyKnown(4))
			result := ex.pollingLoopRegisters(loc, 0xe000, regs)
			assert.Equal(t, test.keep, result.ram.read(0x10).known())
			assert.Equal(t, fullyKnown(4), result.ram.read(0x20))
			assert.Equal(t, regs, ex.pollingLoopRegisters(loc, loc.pc, regs))
		})
	}
}
