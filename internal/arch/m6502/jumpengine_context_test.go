package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestBackwardJumpTableRequiresRAMPointer(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ar := &Arch6502{
		mapper: mem,
	}
	for _, pointer := range []uint16{0x20, 0xff, 0x100, 0x8ff, 0x2000, 0x4016, 0x6000, 0xe000} {
		high := pointer&0xff00 | uint16(byte(pointer+1))
		context := []*offset.DisasmOffset{
			{
				Offset: program.Offset{
					Data: []byte{0xbd, 0, 0xe2},
				},
			},
			{
				Offset: program.Offset{
					Data: []byte{0x8d, byte(pointer), byte(pointer >> 8)},
				},
			},
			{
				Offset: program.Offset{
					Data: []byte{0xbd, 1, 0xe2},
				},
			},
			{
				Offset: program.Offset{
					Data: []byte{0x8d, byte(high), byte(high >> 8)},
				},
			},
		}
		jump := []byte{0x6c, byte(pointer), byte(pointer >> 8)}
		writable := pointer < 0x2000 || pointer == 0x6000
		assert.Equal(t, writable, ar.contextWritesJumpPointer(context, jump), "pointer %04x", pointer)
		_, ramPointer := ar.jumpPointerRAM(pointer)
		assert.Equal(t, writable, ramPointer, "pointer %04x", pointer)
	}
}

type backwardJumpContextCase struct {
	name    string
	code    []byte
	context uint16
	typeID  program.OffsetType
	keep    bool
}

func TestBackwardJumpContextStopsAtBoundaries(t *testing.T) {
	for _, test := range backwardJumpContextCases() {
		t.Run(test.name, func(t *testing.T) {
			mem := &mockMapper{
				offsets: make(map[uint16]*offset.DisasmOffset),
			}
			end := uint16(0x8010)
			start := end - uint16(len(test.code))
			mem.offsets[start] = &offset.DisasmOffset{
				Offset: program.Offset{
					Data: test.code,
					Type: test.typeID,
				},
				Context: test.context,
				Opcode: &Opcode{
					op: cpu6502.Opcodes[test.code[0]],
				},
			}
			ar := &Arch6502{
				mapper:          mem,
				codeBaseAddress: 0x8000,
			}
			instructions, addresses := ar.backwardJumpContext(end, 0x9000)
			assert.Equal(t, test.keep, len(instructions) == 1)
			if test.keep {
				assert.Equal(t, []uint16{start}, addresses)
			}
		})
	}
}

func backwardJumpContextCases() []backwardJumpContextCase {
	return []backwardJumpContextCase{
		{
			name:    "load",
			code:    []byte{0xa9, 1},
			context: 0x9000,
			keep:    true,
		},
		{
			name:    "store",
			code:    []byte{0x85, 0x20},
			context: 0x9000,
			keep:    true,
		},
		{
			name:    "other context",
			code:    []byte{0xa9, 1},
			context: 0x9100,
		},
		{
			name:    "branch",
			code:    []byte{0xd0, 1},
			context: 0x9000,
		},
		{
			name:    "call",
			code:    []byte{0x20, 0, 0xa0},
			context: 0x9000,
		},
		{
			name:    "jump",
			code:    []byte{0x4c, 0, 0xa0},
			context: 0x9000,
		},
		{
			name:    "return",
			code:    []byte{0x60},
			context: 0x9000,
		},
		{
			name:    "unofficial",
			code:    []byte{0x1a},
			context: 0x9000,
		},
		{
			name:    "raw code",
			code:    []byte{0xa9, 1},
			context: 0x9000,
			typeID:  program.CodeAsData,
		},
	}
}
