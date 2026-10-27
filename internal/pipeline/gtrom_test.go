package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestGTROMBankSwitchOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		for _, port := range []uint16{0x5000, 0x7fff} {
			t.Run(fmt.Sprintf("%s/%04X", outputName(format, split), port), func(t *testing.T) {
				cart := newPRGCartridge(111, 0x10000)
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
