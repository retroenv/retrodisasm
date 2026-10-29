package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestInterruptUsesObservedRAMPointer(t *testing.T) {
	for _, pointer := range []uint16{0xff, 0x310, 0xb10, 0x6010} {
		t.Run(fmt.Sprintf("%04X", pointer), func(t *testing.T) {
			high := pointer&0xff00 | uint16(byte(pointer+1))
			cart := ramInterruptTestCart(0xe100, []byte{
				0xa9, 0, 0x8d, byte(pointer), byte(pointer >> 8),
				0xa9, 0x80, 0x8d, byte(high), byte(high >> 8),
				0xa9, 0x42, 0x85, 0x10, 0x60,
			})
			copy(cart.PRG[0xe100:], []byte{0xa6, 0x21, 0x9a, 0xa9, 2, 0x8d, 0, 0xa0,
				0x6c, byte(pointer), byte(pointer >> 8)})
			copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			found := false
			for loc, regs := range ex.seen {
				if loc.pc == 0x8000 && mem.Mapping(loc.state)[4] == 0x4000 {
					found = true
					assert.False(t, regs.ram.read(0x10).known())
					assert.True(t, loc.speculative)
				}
			}
			assert.True(t, found)
		})
	}
}

func TestInterruptPointerKeepsObservedTargetsSeparate(t *testing.T) {
	cart := ramInterruptTestCart(0xe100, []byte{
		0xa9, 0, 0x8d, 0x10, 3, 0xa9, 0x80, 0x8d, 0x11, 3,
		0xa9, 0x10, 0x8d, 0x10, 3, 0x60,
	})
	copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x6c, 0x10, 3})
	copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})
	copy(cart.PRG[0x4010:], []byte{0xa9, 2, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8010))
}

func TestInterruptPointerRejectsUnsupportedPrefixes(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{
			name: "branch loop",
			code: []byte{0xd0, 0xfe, 0x40},
		},
		{name: "call", code: []byte{0x20, 0, 0xe2, 0x6c, 0x10, 3}},
		{name: "unknown bank", code: []byte{0x8d, 0, 0xa0, 0x6c, 0x10, 3}},
		{name: "unknown store address", code: []byte{0x9d, 0, 0, 0x6c, 0x10, 3}},
		{name: "halt", code: []byte{0x02, 0x6c, 0x10, 3}},
		{name: "unofficial", code: []byte{0x04, 0, 0x6c, 0x10, 3}},
		{name: "hardware pointer", code: []byte{0x6c, 0, 0x20}},
		{name: "ROM pointer", code: []byte{0x6c, 0, 0xe2}},
		{name: "return", code: []byte{0x60, 0x6c, 0x10, 3}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := ramInterruptTestCart(0xe100, []byte{0x60})
			copy(cart.PRG[0xe100:], test.code)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Empty(t, ex.interruptPointerCandidates(mem.PowerOn(), 0xe100))
			assert.Empty(t, ex.interruptPointerCandidates(mem.PowerOn(), 0xe100))
		})
	}
}

func TestInterruptPointerFollowsChangedCodeBank(t *testing.T) {
	cart := ramInterruptTestCart(0x8000, []byte{0x60})
	copy(cart.PRG, []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x40})
	copy(cart.PRG[0x4005:], []byte{0x6c, 0x10, 3})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state, handled := mem.Write(mem.PowerOn(), 0xa000, 0)
	assert.True(t, handled)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	pointers := ex.interruptPointerCandidates(state, 0x8000)
	assert.Len(t, pointers, 1)
	assert.Equal(t, uint16(0x310), pointers[0].address)
	assert.Equal(t, pointers, ex.interruptPointerCandidates(state, 0x8000))
}

func TestInterruptPointerRequestsSetterInputs(t *testing.T) {
	cart := ramInterruptTestCart(0xe100, []byte{0xa2, 0, 0xa0, 0x80, 0x20, 0, 0xe3, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x6c, 0x10, 3})
	copy(cart.PRG[0xe300:], []byte{0x8e, 0x10, 3, 0x8c, 0x11, 3, 0x60})
	copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	inputs := cpuDependency(entryX) | cpuDependency(entryY)
	assert.Equal(t, inputs, ex.needs[0xe300]&inputs)
}

func TestInterruptPointerRequiresBothBytes(t *testing.T) {
	cart := ramInterruptTestCart(0xe100, []byte{0xa9, 0, 0x8d, 0x10, 3, 0x60})
	copy(cart.PRG[0xe100:], []byte{0x6c, 0x10, 3})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.Empty(t, ex.indirectInterrupts)
}

func TestRAMInterruptTrampolineUsesIndirectPointer(t *testing.T) {
	cart := ramInterruptTestCart(0x300, []byte{
		0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3,
		0xa9, 0xe1, 0x8d, 2, 3, 0xa2, 0, 0xa0, 0x80, 0x20, 0, 0xe3, 0x60,
	})
	copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x6c, 0x10, 3})
	copy(cart.PRG[0xe300:], []byte{0x8e, 0x10, 3, 0x8c, 0x11, 3, 0x60})
	copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.Len(t, ex.indirectInterrupts, 1)
}

func TestInterruptPointerWrittenBeforeTrampoline(t *testing.T) {
	cart := ramInterruptTestCart(0x300, []byte{
		0xa9, 0, 0x8d, 0x10, 3, 0xa9, 0x80, 0x8d, 0x11, 3,
		0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3, 0xa9, 0xe1, 0x8d, 2, 3, 0x60,
	})
	copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x6c, 0x10, 3})
	copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}
