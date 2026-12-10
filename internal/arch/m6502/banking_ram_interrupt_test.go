package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreRAMInterruptTrampoline(t *testing.T) {
	for _, entry := range []uint16{0, 0x300, 0xb00, 0x6000} {
		reset := []byte{0xa9, 0x4c, 0x8d, byte(entry), byte(entry >> 8),
			0xa2, 0, 0x8e, byte(entry + 1), byte((entry + 1) >> 8),
			0xa0, 0xe2, 0x8c, byte(entry + 2), byte((entry + 2) >> 8), 0x60}
		cart := ramInterruptTestCart(entry, reset)
		_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		found := false
		for _, view := range ex.results().Views {
			if view.Bank == 7 && view.Origin == 0xe000 && slices.Contains(view.Speculative, uint16(0xe200)) {
				found = true
				assert.Equal(t, []mapper.RAMInterruptProgram{{Entry: entry}}, view.RAMInterrupts)
				assert.False(t, slices.Contains(view.KnownCode, uint16(0xe200)))
			}
		}
		assert.True(t, found)
	}
}

func TestRAMInterruptHelperRequestsItsInputs(t *testing.T) {
	cart := ramInterruptTestCart(0x300, []byte{
		0xa9, 0x4c, 0x8d, 0, 3, 0xa2, 0, 0xa0, 0xe2, 0x20, 0, 0xe1, 0x60,
	})
	copy(cart.PRG[0xe100:], []byte{0x8e, 1, 3, 0x8c, 2, 3, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
		return true
	}, 0xe200))
	inputs := cpuDependency(entryX) | cpuDependency(entryY)
	assert.Equal(t, inputs, ex.needs[0xe100]&inputs)
}

func TestRAMInterruptDoesNotCopyMainRegisters(t *testing.T) {
	cart := ramInterruptTestCart(0x300, []byte{
		0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3,
		0xa9, 0xe2, 0x8d, 2, 3, 0xa9, 1, 0x85, 0x10, 0x60,
	})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	found := false
	for loc, regs := range ex.seen {
		if loc.pc != 0xe200 {
			continue
		}
		found = true
		assert.False(t, regs.a.known())
		assert.False(t, regs.x.known())
		assert.False(t, regs.y.known())
		assert.False(t, regs.ram.read(0x10).known())
	}
	assert.True(t, found)
}

func TestRAMInterruptRequiresCompleteJump(t *testing.T) {
	for _, test := range []struct {
		entry uint16
		reset []byte
	}{
		{entry: 0x300, reset: []byte{0xa9, 0x20, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3, 0xa9, 0xe2, 0x8d, 2, 3, 0x60}},
		{entry: 0x300, reset: []byte{0xad, 0x16, 0x40, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3, 0xa9, 0xe2, 0x8d, 2, 3, 0x60}},
		{entry: 0x300, reset: []byte{0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0xe2, 0x8d, 2, 3, 0x60}},
		{entry: 0x2000, reset: []byte{0xa9, 0x4c, 0x8d, 0, 0x20, 0xa9, 0, 0x8d, 1, 0x20, 0xa9, 0xe2, 0x8d, 2, 0x20, 0x60}},
	} {
		cart := ramInterruptTestCart(test.entry, test.reset)
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0xe200))
		assert.Empty(t, ex.ramInterruptEntries())
	}
}

func ramInterruptTestCart(entry uint16, reset []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
		RAM:    1,
	}
	copy(cart.PRG[0xe000:], reset)
	cart.PRG[0xe200] = 0x40
	copy(cart.PRG[0xfffa:], []byte{byte(entry), byte(entry >> 8), 0, 0xe0, 0, 0})

	return cart
}
