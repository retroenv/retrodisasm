package m6502

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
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
