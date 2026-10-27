package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type inferredTransferCase struct {
	name   string
	code   []byte
	hinted bool
	want   bool
}

func TestInferredTransferRequiresExecutableMemory(t *testing.T) {
	for _, test := range inferredTransferCases() {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe200:], test.code)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			if test.hinted {
				mem.OffsetInfo(0xe200).CodeHint = program.CodeOffset
			}
			ar := &Arch6502{
				mapper: mem,
			}
			assert.Equal(t, test.want, ar.AllowInferredEntry(0xe200, 0xe000))
		})
	}
}

func inferredTransferCases() []inferredTransferCase {
	return []inferredTransferCase{
		{
			name: "PPU call",
			code: []byte{0x20, 6, 0x20},
		},
		{
			name: "APU jump",
			code: []byte{0x4c, 0, 0x40},
		},
		{
			name: "expansion I/O jump",
			code: []byte{0x4c, 0, 0x50},
		},
		{
			name: "internal RAM call",
			code: []byte{0x20, 0, 2},
			want: true,
		},
		{
			name: "mirrored RAM call",
			code: []byte{0x20, 0, 9},
			want: true,
		},
		{
			name: "cartridge RAM jump",
			code: []byte{0x4c, 0, 0x60},
			want: true,
		},
		{
			name: "PRG jump",
			code: []byte{0x4c, 0, 0x80},
			want: true,
		},
		{
			name: "ordinary instruction",
			code: []byte{0xa9, 1, 0x60},
			want: true,
		},
		{
			name:   "explicit code hint",
			code:   []byte{0x20, 6, 0x20},
			hinted: true,
			want:   true,
		},
	}
}
