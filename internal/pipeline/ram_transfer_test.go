package pipeline

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCopiedRAMBankTrampolineOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 2,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xc000:], []byte{
				0xa0, 0, 0xb9, 0, 0xc1, 0x99, 0, 6, 0xc8, 0xc0, 8, 0xd0, 0xf5, 0x4c, 0, 6,
			})
			copy(cart.PRG[0xc100:], []byte{0xa9, 1, 0x8d, 0, 0x80, 0x4c, 0, 0x90})
			copy(cart.PRG[0x5000:], []byte{0xa9, 0x42, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
			app, opts, _ := disassembleBanked(t, cart, format, false)
			assert.Equal(t, "lda #$42", app.PRG[1].Offsets[0x1000].Code)
			verifyBankedOutput(t, format, opts, cart, app)
		})
	}
}
