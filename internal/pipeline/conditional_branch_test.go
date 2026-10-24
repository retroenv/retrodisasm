package pipeline

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestUnexploredOperandBranchRoundTrip(t *testing.T) {
	for _, format := range []string{assembler.Ca65, assembler.Asm6} {
		t.Run(format, func(t *testing.T) {
			requireNESAssembler(t, format)
			cart := cartridge.New()
			cart.Mapper = 9
			cart.PRG = make([]byte, 0x10000)
			copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xd0, 1, 0xa9, 0x60, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			app, opts, _ := disassembleBanked(t, cart, format, false)
			bank := app.PRG[len(app.PRG)-1]
			assert.Equal(t, 0xe000, bank.ROMOffset)
			assert.Equal(t, "lda #$60", bank.Offsets[4].Code)
			assert.Empty(t, bank.Offsets[5].Code)
			verifyBankedOutput(t, format, opts, cart, app)
		})
	}
}
