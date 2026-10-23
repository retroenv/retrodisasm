package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInlineCallOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := cartridge.New()
				cart.Mapper = 9
				cart.PRG = make([]byte, 0x10000)
				cart.CHR = nil
				copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0, 0xe2, 3, 0xa9, 0x42, 0x40})
				copy(cart.PRG[0xe100:], []byte{
					0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
					0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
					0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
					0xa0, 1, 0xb1, 0x16, 0x85, 0x18, 0xc8, 0xb1, 0x16, 0x85, 0x19, 0x6c, 0x18, 0,
				})
				cart.PRG[0xe200] = 0x60
				copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.True(t, app.PRG[7].Offsets[3].IsType(program.FunctionReference))
				assert.Equal(t, []byte{3}, app.PRG[7].Offsets[5].Data)
				assert.Equal(t, "lda #$42", app.PRG[7].Offsets[6].Code)
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func TestInlineBankOperandOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := cartridge.New()
				cart.Mapper = 4
				cart.PRG = make([]byte, 0x10000)
				cart.CHR = nil
				copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0, 0xa0, 3, 0x4c, 0, 0xa0})
				copy(cart.PRG[0xe100:], []byte{
					0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
					0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
					0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
					0x20, 0, 0xe2,
					0xa0, 3, 0xb1, 0x16, 0x8d, 1, 0x80, 0x60,
				})
				copy(cart.PRG[0xe200:], []byte{0xa9, 7, 0x8d, 0, 0x80, 0x60})
				copy(cart.PRG[0x6000:], []byte{0xa9, 0x42, 0x60})
				copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Equal(t, "lda #$42", app.PRG[3].Offsets[0].Code)
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}
