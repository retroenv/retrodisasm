package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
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
			assert.Equal(t, knownByte{}, ins.apply(nil, mapper.Snapshot{}, regs).a)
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
		{name: "rotate", opcode: 0x2a},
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
