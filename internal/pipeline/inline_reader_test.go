package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInlineReaderBankOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/split=%t", format, split), func(t *testing.T) {
				cart := inlineReaderCartridge()
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Equal(t, "lda #$02", app.PRG[3].Offsets[6].Code)
				assert.Equal(t, "lda #$77", app.PRG[2].Offsets[0].Code)
				assert.False(t, app.PRG[3].Offsets[3].IsType(program.CodeOffset|program.CodeAsData))
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func inlineReaderCartridge() *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 71,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xc000:], []byte{
		0x20, 0, 0xc2, 0x02, 0x11, 0xff,
		0xa9, 2, 0x8d, 0, 0xc1, 0x20, 0, 0x80, 0x60,
	})
	copy(cart.PRG[0x8000:], []byte{0xa9, 0x77, 0x60})
	copy(cart.PRG[0xc200:], []byte{
		0x68, 0x85, 0x20, 0x68, 0x85, 0x21, 0xa0, 1,
		0xb1, 0x20, 0xc9, 0xff, 0xf0, 3, 0xc8, 0xd0, 0xf7,
		0xc8, 0x98, 0x18, 0x65, 0x20, 0x85, 0x20,
		0xa5, 0x21, 0x69, 0, 0x85, 0x21, 0x6c, 0x20, 0,
	})
	copy(cart.PRG[0xfffc:], []byte{0, 0xc0})

	return cart
}
