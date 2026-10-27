package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestQuattroBlockSwitchOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/split=%t", format, split), func(t *testing.T) {
				cart := quattroCartridge()
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.Len(t, app.PRG, 16)
				for block := range 4 {
					lower := app.PRG[block*4+1]
					upper := app.PRG[block*4+3]
					assert.Equal(t, uint16(0x8000), lower.BaseAddress)
					assert.Equal(t, uint16(0xc000), upper.BaseAddress)
					assert.Equal(t, fmt.Sprintf("lda #$%02X", 0x40+block), lower.Offsets[0].Code)
					assert.Equal(t, fmt.Sprintf("lda #$%02X", 0x50+block), upper.Offsets[13].Code)
				}

				verifyBankedOutput(t, format, opts, cart, app)
			})
		}
	}
}

func quattroCartridge() *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 232,
		PRG:    make([]byte, 0x40000),
	}
	for i := range cart.PRG {
		cart.PRG[i] = 0xff
	}

	for block := range 4 {
		lower := (block*4 + 1) * 0x4000
		upper := (block*4 + 3) * 0x4000
		copy(cart.PRG[lower:], []byte{0xa9, 0x40 + byte(block), 0x60})
		copy(cart.PRG[upper:], []byte{
			0xa9, 1, 0x8d, 0, 0xc0, 0x20, 0, 0x80,
			0xa9, byte((block+1)&3) << 3, 0x8d, 0, 0x80,
			0xa9, 0x50 + byte(block), 0x4c, 0x20, 0xc0,
		})
		copy(cart.PRG[upper+0x20:], []byte{0x4c, 0x20, 0xc0})
		cart.PRG[upper+0x30] = 0x40
		copy(cart.PRG[upper+0x3ffa:], []byte{0x30, 0xc0, 0, 0xc0, 0x30, 0xc0})
	}

	return cart
}
