package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestKnownCarryArithmetic(t *testing.T) {
	for _, test := range []struct {
		name   string
		opcode byte
		left   byte
		right  byte
		carry  byte
		want   byte
		out    byte
	}{
		{name: "add", opcode: 0x69, left: 12, right: 3, want: 15},
		{name: "add carry", opcode: 0x69, left: 255, carry: 1, out: 1},
		{name: "subtract", opcode: 0xe9, left: 12, right: 3, carry: 1, want: 9, out: 1},
		{name: "borrow", opcode: 0xe9, right: 1, carry: 1, want: 255},
		{name: "subtract with borrow", opcode: 0xe9, left: 12, right: 3, want: 8, out: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: uint16(test.right),
			}
			regs := registers{
				a:     fullyKnown(test.left),
				carry: fullyKnown(test.carry),
			}
			got := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, fullyKnown(test.want), got.a)
			assert.Equal(t, fullyKnown(test.out), got.carry)
			assert.Equal(t, got.a, got.nz)
			regs.carry = knownByte{}
			uncertain := ins.apply(nil, mapper.Snapshot{}, regs)
			regs.carry = fullyKnown(test.carry ^ 1)
			other := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, joinKnown(got.a, other.a), uncertain.a)
			expectedCarry := knownByte{}
			if got.carry == other.carry {
				expectedCarry = got.carry
			}

			assert.Equal(t, expectedCarry, uncertain.carry)
		})
	}
}

func TestCarryFlagWrites(t *testing.T) {
	for _, test := range []struct {
		name    string
		opcode  byte
		operand uint16
		want    knownByte
	}{
		{name: "clear", opcode: 0x18, want: fullyKnown(0)},
		{name: "set", opcode: 0x38, want: fullyKnown(1)},
		{name: "preserve", opcode: 0xea, want: fullyKnown(1)},
		{name: "shift left", opcode: 0x0a, want: fullyKnown(1)},
		{name: "shift right", opcode: 0x4a, want: fullyKnown(0)},
		{name: "compare less", opcode: 0xc9, operand: 0x81, want: fullyKnown(0)},
		{name: "compare equal", opcode: 0xc9, operand: 0x80, want: fullyKnown(1)},
		{name: "pull flags", opcode: 0x28},
		{name: "rotate", opcode: 0x2a, want: fullyKnown(1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: test.operand,
			}
			regs := registers{
				a:     fullyKnown(0x80),
				carry: fullyKnown(1),
			}
			assert.Equal(t, test.want, ins.apply(nil, mapper.Snapshot{}, regs).carry)
		})
	}
}

func TestRotateRegisters(t *testing.T) {
	for _, test := range []struct {
		name   string
		opcode byte
		value  knownByte
		carry  knownByte
		want   knownByte
		out    knownByte
	}{
		{name: "left", opcode: 0x2a, value: fullyKnown(0x81), carry: fullyKnown(0), want: fullyKnown(2), out: fullyKnown(1)},
		{name: "left with carry", opcode: 0x2a, value: fullyKnown(0x40), carry: fullyKnown(1), want: fullyKnown(0x81), out: fullyKnown(0)},
		{name: "right", opcode: 0x6a, value: fullyKnown(3), carry: fullyKnown(0), want: fullyKnown(1), out: fullyKnown(1)},
		{name: "right with carry", opcode: 0x6a, value: fullyKnown(2), carry: fullyKnown(1), want: fullyKnown(0x81), out: fullyKnown(0)},
		{
			name:   "unknown carry left",
			opcode: 0x2a,
			value:  fullyKnown(0x81),
			want: knownByte{
				value: 2,
				mask:  0xfe,
			},
			out: fullyKnown(1),
		},
		{
			name:   "unknown carry right",
			opcode: 0x6a,
			value:  fullyKnown(3),
			want: knownByte{
				value: 1,
				mask:  0x7f,
			},
			out: fullyKnown(1),
		},
		{
			name:   "unknown value left",
			opcode: 0x2a,
			carry:  fullyKnown(1),
			want: knownByte{
				value: 1,
				mask:  1,
			},
		},
		{name: "unknown value right", opcode: 0x6a, carry: fullyKnown(0), want: knownByte{mask: 0x80}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ins := flowInstruction{
				op: cpu6502.Opcodes[test.opcode],
			}
			regs := registers{
				a:     test.value,
				carry: test.carry,
			}
			got := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, test.want, got.a)
			assert.Equal(t, test.out, got.carry)
			assert.Equal(t, got.a, got.nz)
		})
	}
}

func TestMemoryRotatePreservesAccumulator(t *testing.T) {
	for _, opcode := range []byte{0x26, 0x66} {
		regs := registers{
			a:     fullyKnown(0x40),
			carry: fullyKnown(0),
		}
		regs.ram.write(0x10, fullyKnown(0x81))
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0x10,
		}
		got := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, regs.a, got.a)
		assert.Equal(t, fullyKnown(1), got.carry)
		want := byte(2)
		if opcode == 0x66 {
			want = 0x40
		}
		assert.Equal(t, fullyKnown(want), got.ram.read(0x10))
	}
}

func TestExploreRotateCarryBankSelection(t *testing.T) {
	for _, branch := range []byte{0x90, 0xb0} {
		cart := &cartridge.Cartridge{
			Mapper: 4,
			PRG:    make([]byte, 0x10000),
		}
		// ROL produces bank 2 and sets carry. BCC keeps bank 3; BCS skips it.
		copy(cart.PRG[0xe000:], []byte{
			0xa9, 7, 0x8d, 0, 0x80,
			0xa9, 0x81, 0x18, 0x2a, branch, 2, 0xa9, 3,
			0x8d, 1, 0x80, 0x4c, 0, 0xa0,
		})
		cart.PRG[0x4000] = 0x60
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.Equal(t, branch == 0xb0, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == 0x4000
		}, 0xa000))
		assert.Equal(t, branch == 0x90, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == 0x6000
		}, 0xa000))
	}
}
