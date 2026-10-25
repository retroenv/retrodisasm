package disasm

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestSplitJumpTable(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9, 0xbe, 0xbc} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("load=%02x/reverse=%t", load, reverse), func(t *testing.T) {
				cart := &cartridge.Cartridge{
					Mapper: 9,
					PRG:    make([]byte, 0x10000),
				}
				copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0xa9, 0x80, 0x40})
				store := byte(0x8d)
				switch load {
				case 0xbe:
					store = 0x8e
				case 0xbc:
					store = 0x8c
				}
				low := []byte{load, 0, 0xe2, store, 0x38, 0x60}
				high := []byte{load, 4, 0xe2, store, 0x39, 0x60}
				if reverse {
					low, high = high, low
				}
				// Both index registers are unknown. The dispatcher must find
				// every target from the separate low-byte and high-byte tables.
				code := append([]byte{0xa6, 0, 0xa4, 1}, low...)
				code = append(code, high...)
				code = append(code, 0x6c, 0x38, 0x60)
				copy(cart.PRG[0xe100:], code)
				copy(cart.PRG[0xe200:], []byte{0, 0x10, 0x20, 0x30, 0xe3, 0xe3, 0xe3, 0xe3})
				for i := range 4 {
					copy(cart.PRG[0xe300+i*16:], []byte{0xa9, byte(i), 0x60})
				}
				copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
				dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				bank := app.PRG[7]
				assert.Equal(t, "lda #$80", bank.Offsets[3].Code)
				for i := range 4 {
					assert.Equal(t, fmt.Sprintf("lda #$%02X", i), bank.Offsets[0x300+i*16].Code)
				}
			})
		}
	}
}

func TestSplitJumpTableBounds(t *testing.T) {
	for _, target := range []uint16{0xe320, 0, 0xfffa, 0xe202} {
		t.Run(fmt.Sprintf("target=%04x", target), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe100:], []byte{
				0xa6, 0, 0xbd, 0, 0xe2, 0x85, 0x16,
				0xbd, 4, 0xe2, 0x85, 0x17, 0x6c, 0x16, 0,
			})
			copy(cart.PRG[0xe200:], []byte{0, 0x10, byte(target), 0x30, 0xe3, 0xe3, byte(target >> 8), 0xe3, 0xe3})
			for i := range 4 {
				copy(cart.PRG[0xe300+i*16:], []byte{0xa9, byte(i), 0x60})
			}
			// A scan past the four-entry arrays would find this false target.
			copy(cart.PRG[0xe3e3:], []byte{0xa9, 0xff, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe1})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			bank := app.PRG[7]
			assert.Equal(t, "lda #$00", bank.Offsets[0x300].Code)
			assert.Equal(t, "lda #$01", bank.Offsets[0x310].Code)
			assert.Equal(t, target == 0xe320, bank.Offsets[0x330].IsType(program.CodeOffset))
			assert.False(t, bank.Offsets[0x3e3].IsType(program.CodeOffset))
		})
	}
}

func TestSplitJumpTableReadsPreviouslyDecodedBytes(t *testing.T) {
	for _, annotated := range []bool{false, true} {
		t.Run(strconv.FormatBool(annotated), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			cart.PRG[0xe000] = 0x60
			copy(cart.PRG[0xe100:], []byte{
				0xa6, 0, 0xbd, 0, 0xe2, 0x85, 0x16,
				0xbd, 2, 0xe2, 0x85, 0x17, 0x6c, 0x16, 0,
			})
			copy(cart.PRG[0xe200:], []byte{0xa9, 0x60, 0xe3, 0xe3, 0x60})
			copy(cart.PRG[0xe3a9:], []byte{0xa9, 0x42, 0x60})
			copy(cart.PRG[0xe360:], []byte{0xa9, 0x43, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			dis.AddAddressToParse(0xe200, 0xe200, 0, nil, false)
			assert.NoError(t, dis.followExecutionFlow(t.Context()))
			assert.Equal(t, "lda #$60", dis.mapper.OffsetInfo(0xe200).Code)
			if annotated {
				dis.mapper.OffsetInfo(0xe200).CodeHint = program.CodeOffset
			}
			dis.AddAddressToParse(0xe100, 0xe100, 0, nil, false)
			assert.NoError(t, dis.followExecutionFlow(t.Context()))
			assert.Equal(t, !annotated, dis.mapper.OffsetInfo(0xe3a9).Code != "")
			assert.Equal(t, !annotated, dis.mapper.OffsetInfo(0xe360).Code != "")
			assert.Equal(t, "lda #$60", dis.mapper.OffsetInfo(0xe200).Code)
		})
	}
}
