package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

type directTransferCase struct {
	name     string
	code     []byte
	target   uint16
	raw      bool
	unparsed bool
	want     bool
}

func TestDirectTransferTargetRequiresEncodedDestination(t *testing.T) {
	for _, test := range slices.Concat(acceptedDirectTransferCases(), rejectedDirectTransferCases()) {
		t.Run(test.name, func(t *testing.T) {
			info := &offset.DisasmOffset{
				Offset: program.Offset{
					Code: "parsed",
					Data: test.code,
					Type: program.CodeOffset,
				},
				Opcode: &Opcode{
					op: cpu6502.Opcodes[test.code[0]],
				},
			}
			if test.raw {
				info.SetType(program.CodeAsData)
			}
			if test.unparsed {
				info.Code = ""
			}
			assert.Equal(t, test.want, directTransferTarget(info, 0x8000, test.target))
		})
	}
	assert.False(t, directTransferTarget(nil, 0x8000, 0x9000))
}

func acceptedDirectTransferCases() []directTransferCase {
	return []directTransferCase{
		{
			name:   "call",
			code:   []byte{0x20, 0, 0x90},
			target: 0x9000,
			want:   true,
		},
		{
			name:   "jump",
			code:   []byte{0x4c, 0, 0x90},
			target: 0x9000,
			want:   true,
		},
		{
			name:   "forward branch",
			code:   []byte{0xd0, 0x10},
			target: 0x8012,
			want:   true,
		},
		{
			name:   "backward branch",
			code:   []byte{0xf0, 0xfd},
			target: 0x7fff,
			want:   true,
		},
	}
}

func rejectedDirectTransferCases() []directTransferCase {
	return []directTransferCase{
		{
			name:   "other call target",
			code:   []byte{0x20, 0, 0x90},
			target: 0x9001,
		},
		{
			name:   "other branch target",
			code:   []byte{0xd0, 0x10},
			target: 0x8013,
		},
		{
			name:   "indirect jump",
			code:   []byte{0x6c, 0, 0x90},
			target: 0x9000,
		},
		{
			name:   "memory read",
			code:   []byte{0xad, 0, 0x90},
			target: 0x9000,
		},
		{
			name:   "memory write",
			code:   []byte{0x8d, 0, 0x90},
			target: 0x9000,
		},
		{
			name:   "raw call",
			code:   []byte{0x20, 0, 0x90},
			target: 0x9000,
			raw:    true,
		},
		{
			name:     "unparsed call",
			code:     []byte{0x20, 0, 0x90},
			target:   0x9000,
			unparsed: true,
		},
		{
			name:   "truncated call",
			code:   []byte{0x20, 0},
			target: 0x9000,
		},
	}
}
