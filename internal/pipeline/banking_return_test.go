package pipeline

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGuessedReturnDoesNotSplitInstruction(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			for _, operand := range []byte{0xad, 0xea} {
				t.Run(fmt.Sprintf("%s/%s/%02x", format, strconv.FormatBool(split), operand), func(t *testing.T) {
					cart := cartridge.New()
					cart.Mapper = 4
					cart.PRG = make([]byte, 0x10000)
					cart.CHR = nil
					copy(cart.PRG[0xe000:], []byte{
						0xa9, 0x46, 0x8d, 0, 0x80, 0x20, 0, 0x80,
						0xa9, 6, 0x8d, 0, 0x80, 0x20, 0, 0x80, 0x40,
					})
					copy(cart.PRG[0x2000:], []byte{0x20, 0, 0xe1, 0x60})
					copy(cart.PRG[0xe100:], []byte{0xa9, 0x46, 0x8d, 0, 0x80, 0x60})
					// A guessed call in bank 1 can return into this LDA operand.
					copy(cart.PRG[0xc000:], []byte{0xa9, 0, 0xa9, operand, 0x60, 2})
					copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
					app, opts, _ := disassembleBanked(t, cart, format, split)
					assert.Equal(t, fmt.Sprintf("lda #$%02X", operand), app.PRG[6].Offsets[2].Code)
					assert.Equal(t, "", app.PRG[6].Offsets[3].Code)
					t.Run("reassembly", func(t *testing.T) {
						verifyBankedOutput(t, format, opts, cart, app)
					})
				})
			}
		}
	}
}

func TestSpeculativeBranchIntoOperandOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := cartridge.New()
			cart.Mapper = 4
			cart.PRG = make([]byte, 0x10000)
			cart.CHR = nil
			copy(cart.PRG[0xe000:], []byte{
				0xa9, 0x46, 0x8d, 0, 0x80, 0x20, 0, 0x80,
				0xa9, 6, 0x8d, 0, 0x80, 0x20, 0, 0x80, 0x40,
			})
			copy(cart.PRG[0x2000:], []byte{0x4c, 0x10, 0x80})
			copy(cart.PRG[0x2010:], []byte{0x20, 0, 0xe1, 0x60})
			copy(cart.PRG[0xe100:], []byte{0xa9, 0x46, 0x8d, 0, 0x80, 0x60})
			copy(cart.PRG[0xc000:], []byte{0xa9, 0, 0xa9, 0xea, 0x60})
			copy(cart.PRG[0xc013:], []byte{0xd0, 0xee, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			app, opts, _ := disassembleBanked(t, cart, format, false)
			assert.Equal(t, "lda #$EA", app.PRG[6].Offsets[2].Code)
			assert.Equal(t, "", app.PRG[6].Offsets[0x13].Code)
			t.Run("reassembly", func(t *testing.T) {
				verifyBankedOutput(t, format, opts, cart, app)
			})
		})
	}
}
