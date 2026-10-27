package pipeline

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCamericaBankOutput(t *testing.T) {
	for format, split := range bankedOutputs() {
		t.Run(outputName(format, split), func(t *testing.T) {
			cart := camericaCartridge()
			app, opts, _ := disassembleBanked(t, cart, format, split)
			assert.Len(t, app.PRG, 4)
			assert.Equal(t, uint16(0xc000), app.PRG[3].BaseAddress)
			for bank := range 3 {
				assert.Equal(t, uint16(0x8000), app.PRG[bank].BaseAddress)
				assert.Equal(t, fmt.Sprintf("lda #$%02X", 0x40+bank), app.PRG[bank].Offsets[0].Code)
			}

			verifyReassembly(t, format, opts, cart, app)
		})
	}
}

func TestCamericaEmulationOutput(t *testing.T) {
	requireNESAssembler(t, assembler.Ca65)
	cart := camericaCartridge()
	app, opts, report := disassembleEmulated(t, cart)
	assert.Contains(t, report, "sample (hinted output): 2 frames, observed 16 instructions, decoded 16 (100.00%)")
	assert.Contains(t, report, "executed CPU views 16, decoded 16, raw 0, missing 0")
	verifyBankedOutput(t, assembler.Ca65, opts, cart, app)
}

func camericaCartridge() *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 71,
		PRG:    make([]byte, 0x10000),
	}
	for i := range cart.PRG {
		cart.PRG[i] = 0xff
	}

	main := make([]byte, 0, 27)
	for bank := range byte(3) {
		main = append(main, 0xa9, bank, 0x8d, 0, 0xc1, 0x20, 0, 0x80)
		copy(cart.PRG[int(bank)*0x4000:], []byte{0xa9, 0x40 + bank, 0x60})
	}

	main = append(main, 0x4c, 0, 0xc0)
	copy(cart.PRG[0xc000:], main)
	cart.PRG[0xc0f0] = 0x40
	cart.PRG[0xc100] = 0
	for bank := range 4 {
		copy(cart.PRG[bank*0x4000+0x3ffa:], []byte{0xf0, 0xc0, 0, 0xc0, 0xf0, 0xc0})
	}

	return cart
}
