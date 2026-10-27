package pipeline

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestStackSavedBankSelectionOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		t.Run(outputName(format, split), func(t *testing.T) {
			cart := newPRGCartridge(4, 0x10000)
			copy(cart.PRG[0xe000:], []byte{0xa9, 3, 0x20, 0, 0xe1, 0x4c, 0, 0xa0})
			// The outer helper keeps the bank number on the stack while
			// the inner helper selects the mapper register.
			copy(cart.PRG[0xe100:], []byte{0x48, 0x20, 0, 0xe2, 0x68, 0x8d, 1, 0x80, 0x60})
			copy(cart.PRG[0xe200:], []byte{0xa9, 7, 0x8d, 0, 0x80, 0x60})
			cart.PRG[0x6000] = 0x60
			cart.PRG[0x4000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			app, opts, _ := disassembleBanked(t, cart, format, split)
			assert.Equal(t, "rts", app.PRG[3].Offsets[0].Code)
			assert.False(t, app.PRG[2].Offsets[0].IsType(program.CodeOffset))
			verifyReassembly(t, format, opts, cart, app)
		})
	}
}
