package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestPlausibleIndirectJumpPointer(t *testing.T) {
	for _, test := range []struct {
		pointer uint16
		want    bool
	}{
		{pointer: 0, want: true},
		{pointer: 0x7ff, want: true},
		{pointer: 0x8ff, want: true},
		{pointer: 0x1fff, want: true},
		{pointer: 0x2002, want: true},
		{pointer: 0x3fff, want: true},
		{pointer: 0x4000, want: true},
		{pointer: 0x4017, want: true},
		{pointer: 0x4018},
		{pointer: 0x428e},
		{pointer: 0x5fff},
		{pointer: 0x6000, want: true},
		{pointer: 0x7fff, want: true},
		{pointer: 0xfffc, want: true},
		{pointer: 0xffff, want: true},
	} {
		ins := flowInstruction{
			op:      cpu6502.Opcodes[0x6c],
			operand: test.pointer,
			size:    3,
		}
		assert.Equal(t, test.want, plausibleInstruction(ins), "pointer %04x", test.pointer)
	}
}

func TestPlausibleMapperControlInstruction(t *testing.T) {
	for _, id := range []uint16{79, 111} {
		mem, err := mapper.New(&Arch6502{}, &cartridge.Cartridge{
			Mapper: id,
			PRG:    make([]byte, 0x10000),
		})
		assert.NoError(t, err)
		address := uint16(0x5000)
		if id == 79 {
			address = 0x4100
		}
		for _, opcode := range []byte{0x8d, 0xad, 0x6c, 0x4c, 0x20, 0x0f} {
			ins := flowInstruction{
				op:      cpu6502.Opcodes[opcode],
				operand: address,
				size:    3,
			}
			want := opcode == 0x8d || opcode == 0xad || opcode == 0x6c
			assert.Equal(t, want, plausibleMappedInstruction(mem, ins), "mapper %d opcode %02x", id, opcode)
			ins.operand = 0x4018
			assert.False(t, plausibleMappedInstruction(mem, ins))
		}
	}
}
