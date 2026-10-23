package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestIndirectBankSelectionOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := cartridge.New()
				cart.Mapper = 9
				cart.PRG = make([]byte, 0x10000)
				cart.CHR = nil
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
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}
