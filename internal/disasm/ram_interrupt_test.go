package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMInterruptTrampolinePreservesKnownOperands(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// The trampoline points at an operand. The ordinary call owns that byte.
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 1, 0x8d, 1, 3,
		0xa9, 0xe2, 0x8d, 2, 3, 0x20, 0, 0xe2, 0x60,
	})
	copy(cart.PRG[0xe200:], []byte{0xa9, 0x60, 0x60})
	copy(cart.PRG[0xfffa:], []byte{0, 3, 0, 0xe0, 0, 0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$60", app.PRG[7].Offsets[0x200].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[0x201].Code)
}
