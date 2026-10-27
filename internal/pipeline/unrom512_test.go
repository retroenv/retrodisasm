package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestUNROM512BankSwitchOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		for _, flash := range []bool{false, true} {
			t.Run(outputName(format, split)+"/flash="+strconv.FormatBool(flash), func(t *testing.T) {
				cart := newPRGCartridge(30, 0x10000)
				code := []byte{0xa9, 0xe2, 0x8d, 0, 0xc8}
				if flash {
					cart.Battery = 1
					// Flash commands do not select a PRG bank.
					code = append(code, 0xa9, 0xaa, 0x8d, 0x55, 0x95)
				}
				code = append(code, 0x20, 0, 0x80, 0x60)
				copy(cart.PRG[0xc000:], code)
				cart.PRG[0xc800] = 0xff
				copy(cart.PRG[0x8000:], []byte{0xa9, 0x42, 0x60})
				copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Len(t, app.PRG, 4)
				assert.Equal(t, "lda #$42", app.PRG[2].Offsets[0].Code)
				assert.Equal(t, "", app.PRG[0].Offsets[0].Code)
				assert.Equal(t, "", app.PRG[1].Offsets[0].Code)
				assert.Equal(t, "rts", app.PRG[3].Offsets[len(code)-1].Code)
				verifyBankedOutput(t, format, opts, cart, app)
			})
		}
	}
}
