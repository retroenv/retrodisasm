package pipeline

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestBankAliasKeepsCalledFunctionAtOutputOrigin(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := aliasFunctionCartridge()
			app, opts, _ := disassembleBanked(t, cart, format, false)
			bank := app.PRG[1]
			assert.Equal(t, uint16(0xa000), bank.BaseAddress)
			assert.Equal(t, []byte{0xa2, 0}, bank.Offsets[0x80].Data)
			assert.NotEmpty(t, bank.Offsets[0x80].Code)
			assert.Equal(t, []byte{0xbd, 0x12, 0x62}, bank.Offsets[0x82].Data)
			assert.NotEmpty(t, bank.Offsets[0x82].Code)
			verifyBankedOutput(t, format, opts, cart, app)
		})
	}
}

func aliasFunctionCartridge() *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	for i := range 32 {
		cart.PRG[0x2000+i] = 0xea
	}
	copy(cart.PRG[0x2020:], []byte{0x4c, 0, 0xa0})
	copy(cart.PRG[0x2080:], []byte{0xa2, 0, 0xbd, 0x12, 0x62, 0xf0, 3, 0xa9, 1, 0x60, 0xa9, 2, 0x60})
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 6, 0x8d, 0, 0x80, 0xa9, 1, 0x8d, 1, 0x80,
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 1, 0x8d, 1, 0x80,
		0x20, 0x80, 0x80, 0x4c, 0, 0xa0,
	})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
