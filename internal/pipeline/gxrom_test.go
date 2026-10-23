package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGxROMBankSwitchOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := cartridge.New()
				cart.Mapper = 66
				cart.PRG = make([]byte, 0x10000)
				cart.CHR = nil
				// The write selects bank 1 before the next instruction.
				copy(cart.PRG, []byte{0xa9, 0x10, 0x8d, 0, 0x90})
				cart.PRG[0x1000] = 0x10
				copy(cart.PRG[0x8005:], []byte{0xa9, 0x42, 0x60})
				copy(cart.PRG[0x7ffc:], []byte{0, 0x80})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Len(t, app.PRG, 2)
				assert.Equal(t, "lda #$10", app.PRG[0].Offsets[0].Code)
				assert.Equal(t, "lda #$42", app.PRG[1].Offsets[5].Code)
				for _, bank := range app.PRG {
					assert.True(t, bank.HasVectors)
				}
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}
