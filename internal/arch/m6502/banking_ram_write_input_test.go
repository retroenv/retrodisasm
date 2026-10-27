package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestIndexedRAMStoreKeepsCallerPointer(t *testing.T) {
	for _, test := range []struct {
		index byte
		store []byte
	}{
		{index: 0xa2, store: []byte{0xa9, 0x5a, 0x95, 0x55}},
		{index: 0xa0, store: []byte{0xa2, 0x5a, 0x96, 0x55}},
		{index: 0xa2, store: []byte{0xa9, 0x5a, 0x9d, 0x55, 0}},
		{index: 0xa0, store: []byte{0xa9, 0x5a, 0x99, 0x55, 0}},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{
			0xa9, 0, 0x85, 0x93, 0xa9, 0xe2, 0x85, 0x94,
			test.index, 0, 0x20, 0, 0xe1, 0x6c, 0x93, 0,
		})
		for index := range 33 {
			cart.PRG[0xe100+index] = 0xea
		}
		copy(cart.PRG[0xe121:], append(test.store, 0x60))
		copy(cart.PRG[0xe200:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
		cart.PRG[0x4000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000), "%X", test.store)
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000), "%X", test.store)
	}
}

func TestRAMWriteIndexSourceUsesWritableRange(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, counterLoopCartridge([]byte{0x60}))
	assert.NoError(t, err)
	for _, test := range []struct {
		opcode   byte
		base     uint16
		mask     byte
		value    byte
		noSource bool
		want     valueSource
	}{
		{opcode: 0x95, want: entryX},
		{opcode: 0x96, want: entryY},
		{opcode: 0xf6, want: entryX},
		{opcode: 0x9d, base: 0x100, want: entryX},
		{opcode: 0x99, base: 0x6000, want: entryY},
		{opcode: 0x9d, base: 0xff80, want: entryX},
		{opcode: 0x9d, base: 0xff80, mask: 0x80},
		{opcode: 0x9d, base: 0xff80, mask: 0x80, value: 0x80, want: entryX},
		{opcode: 0x9d, base: 0x4000},
		{opcode: 0x9d, base: 0x9000},
		{opcode: 0xb5},
		{opcode: 0x0a},
		{opcode: 0x97},
		{opcode: 0x95, mask: 0xff},
		{opcode: 0x95, noSource: true},
	} {
		ins := flowInstruction{
			op:      cpu6502.Opcodes[test.opcode],
			operand: test.base,
		}
		regs := registers{
			x: knownByte{
				value: test.value,
				mask:  test.mask,
				from:  entryX,
			},
			y: knownByte{
				value: test.value,
				mask:  test.mask,
				from:  entryY,
			},
		}
		if test.noSource {
			regs.x.from = noEntry
			regs.y.from = noEntry
		}
		assert.Equal(t, test.want, ins.ramWriteIndexSource(mem, mem.PowerOn(), regs))
	}
}
