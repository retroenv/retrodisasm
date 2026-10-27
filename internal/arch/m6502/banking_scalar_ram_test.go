package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestScalarRAMInputs(t *testing.T) {
	for _, test := range []struct {
		opcode    byte
		addresses []uint16
	}{
		{0x29, []uint16{0x10}},
		{0x05, []uint16{0x10, 0x15}},
		{0x69, []uint16{0x10, 0x14}},
		{0xe5, []uint16{0x10, 0x14, 0x15}},
		{0xc5, []uint16{0x10, 0x15}},
		{0xe4, []uint16{0x11, 0x15}},
		{0xc0, []uint16{0x12}},
		{0x2a, []uint16{0x10, 0x14}},
		{0x66, []uint16{0x14, 0x15}},
		{0xf0, []uint16{0x13}},
		{0x90, []uint16{0x14}},
		{0xa5, nil},
		{0x86, nil},
		{0xe7, nil},
	} {
		regs := registers{
			a: knownByte{
				from: entryRAM + 0x10,
			},
			x: knownByte{
				from: entryRAM + 0x11,
			},
			y: knownByte{
				from: entryRAM + 0x12,
			},
			nz: knownByte{
				from: entryRAM + 0x13,
			},
			carry: knownByte{
				from: entryRAM + 0x14,
			},
		}
		regs.ram.sources = true
		ins := flowInstruction{
			op:      cpu6502.Opcodes[test.opcode],
			operand: 0x15,
		}
		var want valueInputs
		for _, address := range test.addresses {
			want.ram.add(address)
		}
		assert.Equal(t, want, ins.scalarRAMInputs(nil, mapper.Snapshot{}, regs), "opcode %02X", test.opcode)
	}
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x29],
		operand: 3,
	}
	assert.Equal(t, valueInputs{}, ins.scalarRAMInputs(nil, mapper.Snapshot{}, registers{
		a: knownByte{
			from: entryA,
		},
	}))
}
