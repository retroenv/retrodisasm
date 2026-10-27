package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestRTSJumpTableOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		for _, interleaved := range []bool{false, true} {
			for _, load := range []byte{0xbd, 0xb9} {
				t.Run(fmt.Sprintf("%s/interleaved=%t/%02x", outputName(format, split), interleaved, load), func(t *testing.T) {
					cart := newPRGCartridge(9, 0x10000)
					high := byte(2)
					copy(cart.PRG[0xe100:], []byte{0xff, 0xff, 0xe1, 0xe2})
					if interleaved {
						high = 1
						copy(cart.PRG[0xe100:], []byte{0xff, 0xe1, 0xff, 0xe2})
					}
					copy(cart.PRG[0xe000:], []byte{load, high, 0xe1, 0x48, load, 0, 0xe1, 0x48, 0x60})
					copy(cart.PRG[0xe200:], []byte{0xa9, 0x42, 0x60})
					copy(cart.PRG[0xe300:], []byte{0xa2, 0x43, 0x60})
					copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
					app, opts, _ := disassembleBanked(t, cart, format, split)
					assert.Equal(t, "lda #$42", app.PRG[7].Offsets[0x200].Code)
					assert.Equal(t, "ldx #$43", app.PRG[7].Offsets[0x300].Code)
					assert.Empty(t, app.PRG[7].Offsets[0x1ff].Code)
					verifyReassembly(t, format, opts, cart, app)
				})
			}
		}
	}
}

func TestRTSInterleavedTableEndsBeforeCode(t *testing.T) {
	cart := newPRGCartridge(9, 0x10000)
	copy(cart.PRG[0xe000:], []byte{0xbd, 1, 0xe1, 0x48, 0xbd, 0, 0xe1, 0x48, 0x60})
	// Both targets follow the two table entries without a terminator.
	copy(cart.PRG[0xe100:], []byte{3, 0xe1, 6, 0xe1, 0xa9, 0x42, 0x60, 0xa2, 0x43, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	app, opts, _ := disassembleBanked(t, cart, "ca65", false)
	assert.Equal(t, "lda #$42", app.PRG[7].Offsets[0x104].Code)
	assert.Equal(t, "ldx #$43", app.PRG[7].Offsets[0x107].Code)
	verifyBankedOutput(t, "ca65", opts, cart, app)
}
