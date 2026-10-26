package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func knownValue(value byte) knownByte {
	return fullyKnown(value)
}

type applyTest struct {
	name    string
	opcode  byte
	operand uint16
	regs    registers
	want    registers
}

func runApplyTests(t *testing.T, tests []applyTest) {
	t.Helper()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ins := flowInstruction{
				op:      cpu6502.Opcodes[tt.opcode],
				operand: tt.operand,
			}

			got := ins.apply(nil, mapper.Snapshot{}, tt.regs)
			// TestFlowInstructionFlags tests the flag value.
			got.nz = knownByte{}
			got.carry = knownByte{}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFlowInstructionApplyAccumulator(t *testing.T) {
	runApplyTests(t, []applyTest{
		{
			name:    "lda immediate",
			opcode:  0xa9,
			operand: 0x12,
			want:    registers{a: knownValue(0x12)},
		},
		{
			name:    "and immediate",
			opcode:  0x29,
			operand: 0x0f,
			regs:    registers{a: knownValue(0xab)},
			want:    registers{a: knownValue(0x0b)},
		},
		{
			name:    "ora immediate",
			opcode:  0x09,
			operand: 0x0f,
			regs:    registers{a: knownValue(0xa0)},
			want:    registers{a: knownValue(0xaf)},
		},
		{
			name:    "eor immediate",
			opcode:  0x49,
			operand: 0xff,
			regs:    registers{a: knownValue(0x0f)},
			want:    registers{a: knownValue(0xf0)},
		},
		{
			name:    "and with unknown accumulator",
			opcode:  0x29,
			operand: 0x0f,
			// The cleared high bits are known.
			want: registers{a: knownByte{mask: 0xf0}},
		},
		{
			name:    "ora with unknown accumulator",
			opcode:  0x09,
			operand: 0x06,
			// The set bits are known, so a bank select keeps its target.
			want: registers{a: knownByte{
				value: 0x06,
				mask:  0x06,
			}},
		},
		{
			name:   "lsr unknown accumulator",
			opcode: 0x4a,
			want:   registers{a: knownByte{mask: 0x80}},
		},
		{
			name:   "lsr accumulator",
			opcode: 0x4a,
			regs:   registers{a: knownValue(0x03)},
			want:   registers{a: knownValue(0x01)},
		},
	})
}

func TestFlowInstructionApplyRegisters(t *testing.T) {
	runApplyTests(t, []applyTest{
		{
			name:   "tax",
			opcode: 0xaa,
			regs:   registers{a: knownValue(0x05)},
			want: registers{
				a:     knownValue(0x05),
				x:     knownValue(0x05),
				equal: equalAX,
			},
		},
		{
			name:   "inx wraps",
			opcode: 0xe8,
			regs:   registers{x: knownValue(0xff)},
			want:   registers{x: knownValue(0x00)},
		},
		{
			name:    "adc keeps bits with unknown carry",
			opcode:  0x69,
			operand: 0x01,
			regs:    registers{a: knownValue(0x05)},
			want: registers{
				a: knownByte{
					value: 6,
					mask:  0xfe,
				},
			},
		},
		{
			name:   "unofficial forgets all registers",
			opcode: 0x1a, // unofficial NOP
			regs: registers{
				a: knownValue(0x05),
				x: knownValue(0x06),
				y: knownValue(0x07),
			},
			want: registers{
				ram:   unknownRAM(),
				stack: unknownStack(),
			},
		},
	})
}

func TestFlowInstructionStore(t *testing.T) {
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x9d], // STA abs,X
		operand: 0x8000,
	}

	regs := registers{
		a: knownValue(0x03),
		x: knownValue(0x10),
	}

	address, value, known := ins.store(regs)
	assert.True(t, known)
	assert.Equal(t, uint16(0x8010), address)
	assert.Equal(t, knownValue(0x03), value)

	_, _, known = ins.store(registers{a: knownValue(0x03)})
	assert.False(t, known)
}

func TestJoinRegisters(t *testing.T) {
	left := registers{
		a: knownValue(1),
		x: knownValue(2),
		y: knownValue(3),
	}
	right := registers{
		a: knownValue(1),
		x: knownValue(9),
	}

	got := joinRegisters(left, right)
	// The bits that are equal in 2 and 9 stay known.
	assert.Equal(t, registers{
		a: knownValue(1),
		x: knownByte{mask: 0xf4},
	}, got)
}

func TestFlowInstructionFlags(t *testing.T) {
	tests := []struct {
		name    string
		opcode  byte
		operand uint16
		regs    registers
		want    knownByte
	}{
		{name: "lda sets the flags", opcode: 0xa9, operand: 0x80, want: knownValue(0x80)},
		{name: "dex sets the flags", opcode: 0xca, regs: registers{x: knownValue(1)}, want: knownValue(0)},
		{name: "cmp with known operands", opcode: 0xc9, operand: 0x05, regs: registers{a: knownValue(0x05)}, want: knownValue(0)},
		{name: "cmp with unknown accumulator", opcode: 0xc9, operand: 0x05, want: knownByte{}},
		{name: "clc keeps the flags", opcode: 0x18, regs: registers{nz: knownValue(3)}, want: knownValue(3)},
		{name: "adc makes the flags unknown", opcode: 0x69, operand: 1, regs: registers{nz: knownValue(3)}, want: knownByte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ins := flowInstruction{
				op:      cpu6502.Opcodes[tt.opcode],
				operand: tt.operand,
			}
			got := ins.apply(nil, mapper.Snapshot{}, tt.regs)
			assert.Equal(t, tt.want, got.nz)
		})
	}
}

// knownLowBit returns a value with only the lowest bit known, and set.
func knownLowBit() knownByte {
	return knownByte{
		value: 0x01,
		mask:  0x01,
	}
}

func TestBranchTaken(t *testing.T) {
	tests := []struct {
		name  string
		nz    knownByte
		carry knownByte
		taken bool
		known bool
	}{
		{name: cpu6502.BeqName, nz: knownValue(0), taken: true, known: true},
		{name: cpu6502.BneName, nz: knownValue(0), taken: false, known: true},
		// One known set bit tells that the value is not zero.
		{name: cpu6502.BneName, nz: knownLowBit(), taken: true, known: true},
		{name: cpu6502.BeqName, nz: knownByte{mask: 0x01}, known: false},
		{name: cpu6502.BmiName, nz: knownValue(0x80), taken: true, known: true},
		{name: cpu6502.BplName, nz: knownByte{mask: 0x80}, taken: true, known: true},
		{name: cpu6502.BplName, nz: knownByte{mask: 0x7f}, known: false},
		{name: cpu6502.BccName, nz: knownValue(0), known: false},
		{name: cpu6502.BccName, carry: knownValue(0), taken: true, known: true},
		{name: cpu6502.BccName, carry: knownValue(1), known: true},
		{name: cpu6502.BcsName, carry: knownValue(1), taken: true, known: true},
		{name: cpu6502.BcsName, carry: knownValue(0), known: true},
		{name: cpu6502.BcsName, carry: knownByte{}, known: false},
		{name: cpu6502.BvsName, carry: knownValue(1), known: false},
	}
	for _, tt := range tests {
		taken, known := branchTaken(tt.name, tt.nz, tt.carry)
		assert.Equal(t, tt.known, known, tt.name)
		assert.Equal(t, tt.taken, taken, tt.name)
	}
}
