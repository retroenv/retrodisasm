package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestJumpTableUnusedFirstWord checks a dispatcher that reads a table of
// words with the index in A. The caller does not dispatch index 0, and the
// table keeps a zero word for it.
func TestJumpTableUnusedFirstWord(t *testing.T) {
	cart := &cartridge.Cartridge{
		PRG: make([]byte, 0x8000),
	}
	copy(cart.PRG[0x20:], []byte{
		0x0a, 0xa8, // asl a, tay
		0xb9, 0x00, 0x81, 0x85, 0x2e, // lda $8100,y, sta $2E
		0xb9, 0x01, 0x81, 0x85, 0x2f, // lda $8101,y, sta $2F
		0x6c, 0x2e, 0x00, // jmp ($2E)
	})
	copy(cart.PRG[0x100:], []byte{0, 0, 0x00, 0x82, 0x10, 0x82})
	copy(cart.PRG[0x200:], []byte{0xa9, 0x01, 0x60})
	copy(cart.PRG[0x210:], []byte{0xa9, 0x02, 0x60})
	code := []byte{
		0xa5, 0x10, 0xf0, 0x03, // lda $10, beq skip
		0x20, 0x20, 0x80, // jsr dispatch
		0x4c, 0x07, 0x80, // skip: jmp to itself
	}
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[0]
	assert.Equal(t, "lda #$01", bank.Offsets[0x200].Code)
	assert.Equal(t, "lda #$02", bank.Offsets[0x210].Code)
}
