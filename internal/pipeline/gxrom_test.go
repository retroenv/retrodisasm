package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGxROMBankSwitchOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := cartridge.New()
				cart.Mapper = 66
				cart.PRG = make([]byte, 0x10000)
				cart.CHR = nil
				// The write selects bank 1 before the next instruction.
				copy(cart.PRG, []byte{0xa9, 0x10, 0x8d, 0, 0x90})
				cart.PRG[0x1000] = 0x10
				copy(cart.PRG[0x8005:], []byte{0xa9, 0x42, 0x60})
				copy(cart.PRG[0x7ffc:], []byte{0, 0x80})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Len(t, app.PRG, 2)
				assert.Equal(t, "lda #$10", app.PRG[0].Offsets[0].Code)
				assert.Equal(t, "lda #$42", app.PRG[1].Offsets[5].Code)
				for _, bank := range app.PRG {
					assert.True(t, bank.HasVectors)
				}
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func TestGxROMZeroPageBankAndJump(t *testing.T) {
	cart := cartridge.New()
	cart.Mapper = 66
	cart.PRG = make([]byte, 0x20000)
	cart.CHR = nil
	// The bank index and the indirect pointer are stored in zero-page RAM.
	code := []byte{
		0xa2, 3, 0x86, 0x3c, 0x86, 0x3d,
		0xa2, 0x30, 0xa0, 0xe7, 0x86, 0x14, 0x84, 0x15,
		0xa5, 0x3c, 0x0a, 0x0a, 0x18, 0x65, 0x3d, 0xaa,
		0xbd, 0x30, 0xe7, 0x9d, 0x30, 0xe7,
	}
	copy(cart.PRG[0x6700:], code)
	for i := range 16 {
		cart.PRG[0x6730+i] = byte(i/4*16 + i%4)
	}
	copy(cart.PRG[0x18000+0x6700+len(code):], []byte{0x6c, 0x14, 0})
	copy(cart.PRG[0x1e730:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0x7ffc:], []byte{0, 0xe7})
	app, opts, _ := disassembleBanked(t, cart, "ca65", false)
	assert.Equal(t, "lda #$42", app.PRG[3].Offsets[0x6730].Code)
	verifyBankedOutput(t, "ca65", opts, cart, app)
}
