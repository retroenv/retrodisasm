package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestBankPointerFromCallerRegisters(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := cartridge.New()
				cart.Mapper = 9
				cart.PRG = make([]byte, 0x10000)
				cart.CHR = nil
				// The helper returns a pointer built from the caller's A and X.
				// The pointed-to byte selects bank 2 before the jump to $8000.
				copy(cart.PRG[0xe000:], []byte{
					0xa9, 0x80, 0xa2, 0xe2, 0x20, 0, 0xe1,
					0xa0, 0, 0xb1, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
				})
				copy(cart.PRG[0xe100:], []byte{0x85, 0x10, 0x86, 0x11, 0x60})
				cart.PRG[0xe280] = 2
				copy(cart.PRG[0x4000:], []byte{0xa9, 0x42, 0x60})
				copy(cart.PRG[0x6000:], []byte{0xa9, 0x43, 0x60})
				copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Equal(t, "lda #$42", app.PRG[2].Offsets[0].Code)
				assert.Equal(t, "", app.PRG[3].Offsets[0].Code)
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func TestCopiedBankPointerOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := cartridge.New()
			cart.Mapper = 9
			cart.PRG = make([]byte, 0x10000)
			cart.CHR = nil
			copy(cart.PRG[0xe000:], []byte{
				0xa0, 0,
				0xb9, 0, 0xe2, 0x99, 0x10, 0, 0xc8, 0x98, 0xc9, 4, 0xd0, 0xf4,
				0x6c, 0x12, 0,
			})
			copy(cart.PRG[0xe200:], []byte{0, 0, 0, 0xe3})
			copy(cart.PRG[0xe300:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
			copy(cart.PRG[0x4000:], []byte{0xa9, 0x42, 0x60})
			copy(cart.PRG[0x6000:], []byte{0xa9, 0x43, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			app, opts, _ := disassembleBanked(t, cart, format, false)
			assert.Equal(t, "lda #$42", app.PRG[2].Offsets[0].Code)
			assert.Equal(t, "", app.PRG[3].Offsets[0].Code)
			t.Run("reassembly", func(t *testing.T) {
				verifyBankedOutput(t, format, opts, cart, app)
			})
		})
	}
}

func TestCallerRAMBankInputsOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := cartridge.New()
			cart.Mapper = 66
			cart.PRG = make([]byte, 0x20000)
			cart.CHR = nil
			for bank := range 4 {
				base := bank * 0x8000
				copy(cart.PRG[base+0x7000:], []byte{
					0xa9, 8, 0x85, 0x17, 0xa9, 0x80, 0x85, 0x18,
					0xa9, 0, 0x85, 0xf9, 0xa9, 8, 0x85, 0xf2,
					0x20, 0, 0xf1, 0x6c, 0x17, 0,
				})
				copy(cart.PRG[base+0x7100:], []byte{
					0xa5, 0xf2, 0x0a, 0x0a, 0x05, 0xf9, 0xa8,
					0xb9, 0, 0xf2, 0x99, 0, 0xf2, 0x60,
				})
				cart.PRG[base+0x7220] = 0x20
				copy(cart.PRG[base+8:], []byte{0xa9, byte(bank), 0x60})
				copy(cart.PRG[base+0x7ffc:], []byte{0, 0xf0})
			}
			app, opts, _ := disassembleBanked(t, cart, format, false)
			assert.Equal(t, "lda #$02", app.PRG[2].Offsets[8].Code)
			assert.Equal(t, "", app.PRG[3].Offsets[8].Code)
			t.Run("reassembly", func(t *testing.T) {
				verifyBankedOutput(t, format, opts, cart, app)
			})
		})
	}
}
