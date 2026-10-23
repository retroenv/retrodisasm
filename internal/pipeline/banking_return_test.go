package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGuessedReturnDoesNotSplitInstruction(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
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
				copy(cart.PRG[0xc000:], []byte{0xa9, 0, 0xa9, 0xad, 0x60, 2})
				copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Equal(t, "lda #$AD", app.PRG[6].Offsets[2].Code)
				assert.Equal(t, "", app.PRG[6].Offsets[3].Code)
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}
