package pipeline

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestIndirectBankSelectionOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		t.Run(outputName(format, split), func(t *testing.T) {
			cart := newPRGCartridge(9, 0x10000)
			copy(cart.PRG[0xe000:], []byte{
				0x20, 0, 0xe1, 0xa0, 1, 0xb1, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
			})
			copy(cart.PRG[0xe100:], []byte{0xa9, 0, 0x85, 0x10, 0xa9, 0xe2, 0x85, 0x11, 0x60})
			cart.PRG[0xe201] = 2
			cart.PRG[0x4000] = 0x60
			cart.PRG[0x6000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			app, opts, _ := disassembleBanked(t, cart, format, split)
			assert.Equal(t, "rts", app.PRG[2].Offsets[0].Code)
			assert.False(t, app.PRG[3].Offsets[0].IsType(program.CodeOffset))
			verifyReassembly(t, format, opts, cart, app)
		})
	}
}
