package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInvertedUNROMBankOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/split=%t", format, split), func(t *testing.T) {
				cart := invertedUNROMCartridge()
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Len(t, app.PRG, 4)
				assert.Equal(t, uint16(0x8000), app.PRG[0].BaseAddress)
				for bank := 1; bank < 4; bank++ {
					assert.Equal(t, uint16(0xc000), app.PRG[bank].BaseAddress)
					assert.Equal(t, fmt.Sprintf("lda #$%02X", 0x40+bank), app.PRG[bank].Offsets[0].Code)
				}
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func invertedUNROMCartridge() *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 180,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x2000),
	}
	for i := range cart.PRG {
		cart.PRG[i] = 0xff
	}
	var main []byte
	for bank := byte(1); bank < 4; bank++ {
		main = append(main, 0xa9, bank, 0x8d, 0, 0x81, 0x20, 0, 0xc0)
		copy(cart.PRG[int(bank)*0x4000:], []byte{0xa9, 0x40 + bank, 0x60})
	}
	main = append(main, 0x4c, 0, 0x80)
	copy(cart.PRG, main)
	cart.PRG[0xf0] = 0x40
	for bank := range 4 {
		copy(cart.PRG[bank*0x4000+0x3ffa:], []byte{0xf0, 0x80, 0, 0x80, 0xf0, 0x80})
	}
	return cart
}
