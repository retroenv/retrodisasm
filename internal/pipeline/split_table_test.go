package pipeline

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestSplitJumpTableOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		t.Run(outputName(format, split), func(t *testing.T) {
			cart := newPRGCartridge(9, 0x10000)
			copy(cart.PRG[0xe100:], []byte{
				0xa6, 0, 0xbd, 0xfe, 0xdf, 0x85, 0x16,
				0xbd, 2, 0xe0, 0x85, 0x17, 0x6c, 0x16, 0,
			})
			// The low-byte array crosses a physical bank boundary.
			copy(cart.PRG[0xdffe:], []byte{0, 0x10, 0x20, 0x30, 0xe3, 0xe3, 0xe3, 0xe3})
			for i := range 4 {
				copy(cart.PRG[0xe300+i*16:], []byte{0xa9, byte(i), 0x60})
			}
			copy(cart.PRG[0xfffc:], []byte{0, 0xe1})
			app, opts, _ := disassembleBanked(t, cart, format, split)
			for i := range 4 {
				assert.True(t, app.PRG[7].Offsets[0x300+i*16].IsType(program.CodeOffset))
			}
			verifyReassembly(t, format, opts, cart, app)
		})
	}
}
