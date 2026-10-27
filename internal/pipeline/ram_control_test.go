package pipeline

import (
	"testing"
	"time"

	"github.com/retroenv/retrodisasm/internal/emulation"
	"github.com/retroenv/retrodisasm/internal/quality"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMLoaderResumesAfterROMHelper(t *testing.T) {
	result, err := emulation.Run(t.Context(), ramLoaderCartridge(), emulation.Options{
		Frames:  2,
		Timeout: 5 * time.Second,
	})
	assert.NoError(t, err)
	sample := quality.Sample{
		Frames:       result.Frames,
		Opcodes:      result.Code,
		Operands:     result.Operands,
		Views:        result.Views,
		OperandViews: result.OperandViews,
	}
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := ramLoaderCartridge()
			app, opts, _ := disassembleBanked(t, cart, format, false)
			assert.Equal(t, "lda #$42", app.PRG[3].Offsets[0x1000].Code)
			coverage := quality.Measure(app, sample)
			assert.Len(t, coverage.Decoded, len(sample.Opcodes))
			assert.Empty(t, coverage.Conflicts)
			assert.Len(t, coverage.DecodedViews, len(sample.Views))
			verifyBankedOutput(t, format, opts, cart, app)
		})
	}
}

func ramLoaderCartridge() *cartridge.Cartridge {
	code := []byte{
		0xa5, 0x10, 0xc9, 8, 0xd0, 10,
		0xa9, 2, 0x8d, 0, 0x80, 0x20, 0, 0xc3,
		0xa5, 0x10, 0x8d, 0, 0x80, 0x4c, 0, 0x90,
	}
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 0x20000),
	}
	setup := make([]byte, 0, 5*len(code)+7)
	setup = append(setup, 0xa9, 8, 0x85, 0x10)
	for i, value := range code {
		address := uint16(0x300 + i)
		setup = append(setup, 0xa9, value, 0x8d, byte(address), byte(address>>8))
	}

	setup = append(setup, 0x4c, 0, 3)
	copy(cart.PRG[0x1c000:], setup)
	copy(cart.PRG[0x1c300:], []byte{0xa9, 3, 0x85, 0x10, 0x60})
	copy(cart.PRG[0xd000:], []byte{0xa9, 0x42, 0x4c, 0, 0x90})
	copy(cart.PRG[0x1fffc:], []byte{0, 0xc0})

	return cart
}
