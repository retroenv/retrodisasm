package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type partialStoreTest struct {
	name  string
	low   knownByte
	high  knownByte
	index knownByte
	first uint16
	last  uint16
}

func TestPartialIndirectStoreKeepsOtherRAM(t *testing.T) {
	for _, test := range []partialStoreTest{
		{
			name:  "unknown low byte",
			high:  fullyKnown(5),
			index: fullyKnown(1),
			first: 0x501,
			last:  0x600,
		},
		{
			name: "partial low byte and index",
			low: knownByte{
				value: 0x80,
				mask:  0xf0,
			},
			high: fullyKnown(5),
			index: knownByte{
				value: 4,
				mask:  0xfc,
			},
			first: 0x584,
			last:  0x596,
		},
		{
			name:  "RAM mirror",
			high:  fullyKnown(0x1f),
			index: fullyKnown(1),
			first: 0x701,
			last:  0x7ff,
		},
		{
			name: "address wrap",
			low: knownByte{
				value: 0xf0,
				mask:  0xf0,
			},
			high:  fullyKnown(0xff),
			index: fullyKnown(0xff),
			first: 0xef,
			last:  0xfe,
		},
		{
			name: "partial high byte",
			high: knownByte{
				value: 4,
				mask:  0xfe,
			},
			index: fullyKnown(1),
			first: 0x401,
			last:  0x600,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertPartialIndirectStore(t, test)
		})
	}
}

func TestPartialAbsoluteStoreKeepsOtherRAM(t *testing.T) {
	for _, test := range []struct {
		base  uint16
		first uint16
		last  uint16
	}{
		{
			base:  0x7f0,
			first: 0x10,
			last:  0x1f,
		},
		{
			base:  0x6000,
			first: 0x820,
			last:  0x82f,
		},
		{
			base:  0xffff,
			first: 0x1f,
			last:  0x2e,
		},
	} {
		for _, opcode := range []byte{0x9d, 0x99} {
			index := knownByte{
				value: 0x20,
				mask:  0xf0,
			}
			regs := registers{
				a: fullyKnown(0),
				x: index,
				y: index,
			}
			ins := flowInstruction{
				op:      cpu6502.Opcodes[opcode],
				operand: test.base,
			}
			assertPartialStoreRange(t, ins, regs, test.first, test.last)
		}
	}
}

func TestPartialStoreKeepsRAMBankSelector(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 2, 0x85, 0x93,
		0xad, 0x16, 0x40, 0x85, 0x10,
		0xa9, 5, 0x85, 0x11, 0xa0, 1, 0xa9, 0xff, 0x91, 0x10,
		0xa5, 0x93, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
	})
	for bank := range 4 {
		cart.PRG[bank*0x2000] = 0x60
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	for _, bank := range []int{0, 0x2000, 0x6000} {
		assert.False(t, markedEntry(mem, ex, lowerBank(bank), 0x8000))
	}
}

func assertPartialIndirectStore(t *testing.T, test partialStoreTest) {
	t.Helper()
	regs := registers{
		a: fullyKnown(0),
		y: test.index,
	}
	regs.ram.values.write(0x10, test.low)
	regs.ram.values.write(0x11, test.high)
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x91],
		operand: 0x10,
	}
	assertPartialStoreRange(t, ins, regs, test.first, test.last)
}

func assertPartialStoreRange(t *testing.T, ins flowInstruction, regs registers, first, last uint16) {
	t.Helper()
	for address := range uint16(ramAddressCount) {
		if address != 0x10 && address != 0x11 {
			regs.ram.values.write(address, fullyKnown(0xff))
		}
	}

	result := ins.apply(nil, mapper.Snapshot{}, regs)
	for address := range uint16(ramAddressCount) {
		written := address >= first && address <= last
		assert.Equal(t, written, result.ram.written.contains(address), "RAM %04X", address)
		if address != 0x10 && address != 0x11 {
			want := fullyKnown(0xff)
			if written {
				want = knownByte{}
			}
			assert.Equal(t, want, result.ram.read(address), "RAM %04X", address)
		}
	}
}
