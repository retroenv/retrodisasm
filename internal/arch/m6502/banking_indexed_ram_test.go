package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestUnknownIndexedStoresKeepUnrelatedZeroPage(t *testing.T) {
	for _, opcode := range []byte{0x9d, 0x99, 0x1e, 0x91} {
		for _, test := range []struct {
			base uint16
			keep bool
		}{
			{base: 0x00ff, keep: true},
			{base: 0x0100, keep: true},
			{base: 0x0679, keep: true},
			{base: 0x0700, keep: true},
			{base: 0x0701, keep: true},
			{base: 0x08ff, keep: true},
			{base: 0x0900, keep: true},
			{base: 0x0fff},
			{base: 0x17ff},
			{base: 0x1fff, keep: true},
			{base: 0x6000, keep: true},
			{base: 0x8000, keep: true},
			{base: 0xff00, keep: true},
			{base: 0xff01, keep: true},
			{base: 0xffff},
		} {
			var regs registers
			regs.ram.write(0x0e, fullyKnown(3))
			regs.ram.supplied = ramInputs{zero: [4]uint64{1 << 14}}
			ins := flowInstruction{
				op:      cpu6502.Opcodes[opcode],
				operand: test.base,
			}
			if opcode == 0x91 {
				ins.operand = 0xff
				regs.ram.write(0xff, fullyKnown(byte(test.base)))
				regs.ram.write(0, fullyKnown(byte(test.base>>8)))
			}
			want := knownByte{}
			if test.keep {
				want = fullyKnown(3)
			}
			result := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, want, result.ram.read(0x0e),
				"opcode %02x, base %04x", opcode, test.base)
		}
	}
}

func TestOrZeroKeepsEntryRegister(t *testing.T) {
	for _, entry := range []valueSource{entryA, entryX, entryY} {
		value := knownByte{from: entry}
		assert.Equal(t, value, orKnown(value, fullyKnown(0)))
		assert.Equal(t, value, orKnown(fullyKnown(0), value))
		assert.Equal(t, knownByte{}, orKnown(value, knownByte{mask: 0x7f}))
		assert.Equal(t, fullyKnown(0xff), orKnown(value, fullyKnown(0xff)))
	}
}

func TestExploreIndexedMapperStoreRequestsIndex(t *testing.T) {
	for _, opcodes := range [][2]byte{{0xa2, 0x9d}, {0xa0, 0x99}} {
		cart := &cartridge.Cartridge{
			Mapper: 66,
			PRG:    make([]byte, 0x10000),
		}
		for bank := range 2 {
			base := bank * 0x8000
			cart.PRG[base+0x10] = 0x10
			copy(cart.PRG[base+0x6000:], []byte{opcodes[0], 0x10, 0x20, 0, 0xe1, 0x4c, 0, 0x90})
			copy(cart.PRG[base+0x6100:], []byte{0xa9, 0x10, opcodes[1], 0, 0x80, 0x60})
			cart.PRG[base+0x1000] = 0x60
			copy(cart.PRG[base+0x7ffc:], []byte{0, 0xe0})
		}
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x8000), 0x9000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
	}
}

func TestExploreIndirectStoreKeepsOtherPointer(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0, 0xa9, 0x60, 0x85, 1,
		0xa9, 0x80, 0x85, 0x10, 0xa9, 0xe1, 0x85, 0x11,
		0xa9, 1, 0x91, 0, 0x6c, 0x10, 0,
	})
	copy(cart.PRG[0xe180:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}
