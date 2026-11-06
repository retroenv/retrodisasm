package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestCallContinuationHelper checks short helpers that pull the return
// address and end with an indirect jump. A helper that adds one to the return
// address continues after the call, so the bytes after the call are code. A
// helper that reads a target from the bytes after the call is a dispatcher.
func TestCallContinuationHelper(t *testing.T) {
	continuation := []byte{
		0x68, 0x18, 0x69, 0x01, 0x85, 0x16, // pla, clc, adc #1, sta $16
		0x68, 0x69, 0x00, 0x85, 0x17, // pla, adc #0, sta $17
	}
	callerReturn := []byte{0x68, 0x85, 0x14, 0x68, 0x85, 0x15} // pla, sta $14, pla, sta $15
	for _, test := range []struct {
		name   string
		helper [][]byte
		after  []byte
		code   bool
	}{
		{
			name:   "continuation",
			helper: [][]byte{continuation, callerReturn, {0x6c, 0x16, 0}},
			after:  []byte{0xa9, 0x01, 0x4c, 0x07, 0x80},
			code:   true,
		},
		{
			name:   "continuation with saved accumulator",
			helper: [][]byte{{0xaa}, continuation, callerReturn, {0xa0, 0, 0x8a, 0x6c, 0x16, 0}},
			after:  []byte{0xa9, 0x01, 0x4c, 0x07, 0x80},
			code:   true,
		},
		{
			name: "continuation without caller return",
			// The return address is not consumed, so the helper is no
			// dispatcher either.
			helper: [][]byte{continuation, {0x6c, 0x16, 0}},
			after:  []byte{0xa9, 0x01, 0x4c, 0x07, 0x80},
			code:   true,
		},
		{
			name: "inline table",
			helper: [][]byte{
				{0x0a, 0xa8, 0x68, 0x85, 0x04, 0x68, 0x85, 0x05},             // asl a, tay, pla, sta $04, pla, sta $05
				{0xc8, 0xb1, 0x04, 0x85, 0x06, 0xc8, 0xb1, 0x04, 0x85, 0x07}, // iny, lda ($04),y, sta $06, ...
				{0x6c, 0x06, 0},
			},
			after: []byte{0x00, 0x81},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
			}
			var helper []byte
			for _, part := range test.helper {
				helper = append(helper, part...)
			}
			copy(cart.PRG[0x1000:], helper)
			copy(cart.PRG[0x100:], []byte{0xa9, 0x02, 0x4c, 0x02, 0x81})
			code := append([]byte{0xa9, 0, 0x20, 0, 0x90}, test.after...)
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			bank := app.PRG[0]
			assert.Equal(t, test.code, bank.Offsets[5].Code == "lda #$01")
			assert.Equal(t, !test.code, bank.Offsets[0x100].Code == "lda #$02")
		})
	}
}
