package pipeline

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestImportedOperandLabelOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		t.Run(outputName(format, split), func(t *testing.T) {
			cart := newPRGCartridge(9, 0x10000)
			// The interrupt reads an operand in the reset handler.
			copy(cart.PRG, []byte{0xad, 1, 0xe0, 0x40})
			copy(cart.PRG[0xe000:], []byte{0xa9, 0x42, 0x60})
			copy(cart.PRG[0xfffa:], []byte{0, 0x80, 0, 0xe0})
			app, opts, _ := disassembleBanked(t, cart, format, split)
			bank := app.PRG[7]
			assert.Equal(t, "lda #$42", bank.Offsets[0].Code)
			assert.Equal(t, []byte{0xa9, 0x42}, bank.Offsets[0].Data)
			found := false
			for _, value := range bank.Constants {
				found = found || value == 0xe001
			}
			assert.True(t, found)
			verifyReassembly(t, format, opts, cart, app)
		})
	}
}
