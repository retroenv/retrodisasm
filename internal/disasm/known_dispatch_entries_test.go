package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// A known RAM index must not remove other entries of the same code table.
func TestKnownRAMDispatchKeepsOtherCodeEntries(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x85, 0x10, 0x20, 0, 0xe1, 0x40})
	copy(cart.PRG[0xe100:], []byte{0xa6, 0x10, 0xbd, 0, 0xe2, 0x85, 0x41, 0xe8, 0xbd, 0, 0xe2, 0x85, 0x40, 0x6c, 0x40, 0})
	copy(cart.PRG[0xe200:], []byte{0xe3, 0, 0xe3, 0x10, 0xe3, 0x20, 0, 0})
	cart.PRG[0xe300] = 0x60
	copy(cart.PRG[0xe310:], []byte{0xa9, 7, 0x60})
	copy(cart.PRG[0xe320:], []byte{0xa9, 9, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[7]
	assert.Equal(t, "lda #$07", bank.Offsets[0x310].Code)
	assert.Equal(t, "lda #$09", bank.Offsets[0x320].Code)
}
