package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGTROMBankSwitchOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			for _, port := range []uint16{0x5000, 0x7fff} {
				t.Run(fmt.Sprintf("%s/%t/%04X", format, split, port), func(t *testing.T) {
					cart := cartridge.New()
					cart.Mapper = 111
					cart.PRG = make([]byte, 0x10000)
					cart.CHR = nil
					copy(cart.PRG, []byte{0xa9, 0xf1, 0x8d, byte(port), byte(port >> 8)})
					copy(cart.PRG[0x8005:], []byte{0xa9, 0x42, 0x60})
					copy(cart.PRG[0x7ffc:], []byte{0, 0x80})
					app, opts, _ := disassembleBanked(t, cart, format, split)
					assert.Len(t, app.PRG, 2)
					assert.Equal(t, "lda #$42", app.PRG[1].Offsets[5].Code)
					assert.Empty(t, app.PRG[0].Offsets[5].Code)
					verifyBankedOutput(t, format, opts, cart, app)
				})
			}
		}
	}
}
