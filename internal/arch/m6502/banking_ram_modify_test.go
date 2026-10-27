package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMModifyResults(t *testing.T) {
	for _, test := range []struct {
		name   string
		opcode byte
		input  byte
		carry  byte
		want   byte
		out    byte
	}{
		{name: "increment wrap", opcode: 0xe6, input: 0xff, carry: 1, want: 0, out: 1},
		{name: "decrement wrap", opcode: 0xc6, input: 0, carry: 1, want: 0xff, out: 1},
		{name: "shift left", opcode: 0x06, input: 0x81, want: 2, out: 1},
		{name: "shift right", opcode: 0x46, input: 0x81, want: 0x40, out: 1},
		{name: "rotate left", opcode: 0x26, input: 0x80, carry: 1, want: 1, out: 1},
		{name: "rotate right", opcode: 0x66, input: 1, carry: 1, want: 0x80, out: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			regs := registers{
				a:     fullyKnown(0x42),
				carry: fullyKnown(test.carry),
			}
			regs.ram.write(0x10, fullyKnown(test.input))
			regs.ram.write(0x11, fullyKnown(0x33))
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: 0x10,
			}
			got := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, fullyKnown(test.want), got.ram.read(0x10))
			assert.Equal(t, fullyKnown(test.want), got.nz)
			assert.Equal(t, fullyKnown(test.out), got.carry)
			assert.Equal(t, regs.a, got.a)
			assert.Equal(t, fullyKnown(0x33), got.ram.read(0x11))
		})
	}
}

func TestRAMModifyAddressing(t *testing.T) {
	for _, opcode := range []byte{0xe6, 0xf6, 0xee, 0xfe} {
		regs := registers{
			x: fullyKnown(3),
		}
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0x10,
		}
		if ins.op.Addressing == cpu6502.AbsoluteAddressing || ins.op.Addressing == cpu6502.AbsoluteXAddressing {
			ins.operand += 0x800
		}
		address, known := ins.address(regs)
		assert.True(t, known)
		regs.ram.write(address&0x7ff, fullyKnown(3))
		got := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, fullyKnown(4), got.ram.read(address&0x7ff))
	}
}

func TestRAMModifyPartialInputs(t *testing.T) {
	for _, test := range []struct {
		opcode byte
		value  knownByte
		want   knownByte
	}{
		{opcode: 0xe6},
		{opcode: 0xc6},
		{
			opcode: 0x06,
			want: knownByte{
				mask: 1,
			},
		},
		{
			opcode: 0x46,
			want: knownByte{
				mask: 0x80,
			},
		},
		{
			opcode: 0x26,
			value:  fullyKnown(0x40),
			want: knownByte{
				value: 0x80,
				mask:  0xfe,
			},
		},
		{
			opcode: 0x66,
			value:  fullyKnown(0x80),
			want: knownByte{
				value: 0x40,
				mask:  0x7f,
			},
		},
	} {
		regs := registers{}
		regs.ram.write(0x10, test.value)
		ins := flowInstruction{
			op:      cpu6502.Opcodes[test.opcode],
			operand: 0x10,
		}
		got := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, test.want, got.ram.read(0x10))
		assert.Equal(t, test.want, got.nz)
	}
}

func TestExploreModifiedRAMBankSelection(t *testing.T) {
	for _, test := range []struct {
		opcode byte
		input  byte
	}{
		{opcode: 0xe6, input: 1},
		{opcode: 0xc6, input: 3},
		{opcode: 0x06, input: 1},
		{opcode: 0x46, input: 4},
		{opcode: 0x26, input: 1},
		{opcode: 0x66, input: 4},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{
			0xa9, test.input, 0x85, 0x10, 0x18, test.opcode, 0x10,
			0xa5, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
		})
		for bank := range 7 {
			cart.PRG[bank*0x2000] = 0x60
		}
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		for bank := range 8 {
			if bank != 2 {
				assert.False(t, markedEntry(mem, ex, lowerBank(bank*0x2000), 0x8000))
			}
		}
	}
}
