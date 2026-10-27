package pipeline

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestKnownModulePointerKeepsOtherVectorCode(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := moduleVectorCartridge()
			app, opts, _ := disassembleBanked(t, cart, format, false)
			assert.Equal(t, "lda #$42", app.PRG[7].Offsets[0x200].Code)
			assert.Equal(t, "lda #$43", app.PRG[7].Offsets[0x210].Code)
			assert.Contains(t, app.PRG[7].Offsets[0x106].Code, "jmp ")
			verifyBankedOutput(t, format, opts, cart, app)
		})
	}
}

func TestModuleVectorsUseWritableRAMPointers(t *testing.T) {
	for _, pointer := range []uint16{0x0600, 0x6013, 0x07ff} {
		cart := moduleVectorCartridge()
		high := pointer&0xff00 | uint16(byte(pointer+1))
		copy(cart.PRG[0xe000:], []byte{
			0xa9, 3, 0x8d, byte(pointer), byte(pointer >> 8),
			0xa9, 0xe1, 0x8d, byte(high), byte(high >> 8),
			0x20, 0, 0xe1, 0x60,
		})
		copy(cart.PRG[0xe100:], []byte{0x6c, byte(pointer), byte(pointer >> 8)})
		app, opts, _ := disassembleBanked(t, cart, "ca65", false)
		assert.Equal(t, "lda #$42", app.PRG[7].Offsets[0x200].Code)
		assert.Equal(t, "lda #$43", app.PRG[7].Offsets[0x210].Code)
		verifyBankedOutput(t, "ca65", opts, cart, app)
	}
}

func TestModuleVectorsKeepRecognizedDataExports(t *testing.T) {
	for _, source := range []string{"reset", "module"} {
		t.Run(source, func(t *testing.T) {
			cart := moduleVectorCartridge()
			copy(cart.PRG[0xe000:], []byte{
				0xa9, 3, 0x85, 0x13, 0xa9, 0xe1, 0x85, 0x14,
				0x20, 0, 0xe1, 0xa9, 0, 0x20, 0x50, 0xe2, 0x60,
			})
			if source == "module" {
				copy(cart.PRG[0xe000:], []byte{0xa9, 3, 0x85, 0x13, 0xa9, 0xe1, 0x85, 0x14, 0x20, 0, 0xe1, 0x60})
				copy(cart.PRG[0xe210:], []byte{0xa9, 0, 0x20, 0x50, 0xe2, 0x60})
			}
			copy(cart.PRG[0xe109:], []byte{0x4c, 0, 0xe3})
			copy(cart.PRG[0xe250:], []byte{
				0x86, 0x3f, 0x0a, 0xaa,
				0xbd, 0, 0xe3, 0x85, 0x15,
				0xbd, 1, 0xe3, 0x85, 0x16,
				0xa6, 0x3f, 0x6c, 0x15, 0,
			})
			copy(cart.PRG[0xe300:], []byte{0x9a, 0xe4, 0x9a, 0xe5})
			copy(cart.PRG[0xe49a:], []byte{0xa9, 1, 0x60})
			copy(cart.PRG[0xe59a:], []byte{0xa9, 2, 0x60})
			app, opts, _ := disassembleBanked(t, cart, "ca65", false)
			assert.True(t, app.PRG[7].Offsets[0x300].IsType(program.FunctionReference))
			assert.Empty(t, app.PRG[7].Offsets[0x109].Code)
			verifyBankedOutput(t, "ca65", opts, cart, app)
		})
	}
}

func TestModuleVectorKeepsFunctionWithUnofficialBody(t *testing.T) {
	cart := moduleVectorCartridge()
	copy(cart.PRG[0xe210:], []byte{0xa9, 0x43, 0xa7, 0x10, 0x60})
	app, opts, _ := disassembleBanked(t, cart, "ca65", false)
	assert.Equal(t, "lda #$43", app.PRG[7].Offsets[0x210].Code)
	assert.True(t, app.PRG[7].Offsets[0x212].IsType(program.CodeAsData))
	assert.Equal(t, "rts", app.PRG[7].Offsets[0x214].Code)
	verifyBankedOutput(t, "ca65", opts, cart, app)
}

func TestModuleVectorKeepsFunctionAfterUnusedSlot(t *testing.T) {
	cart := moduleVectorCartridge()
	copy(cart.PRG[0xe100:], []byte{
		0x6c, 0x13, 0,
		0x4c, 0, 0xe2,
		0x4c, 0x20, 0xe2,
		0x4c, 0x10, 0xe2,
	})
	app, opts, _ := disassembleBanked(t, cart, "ca65", false)
	assert.Equal(t, "lda #$43", app.PRG[7].Offsets[0x210].Code)
	assert.Empty(t, app.PRG[7].Offsets[0x220].Code)
	verifyBankedOutput(t, "ca65", opts, cart, app)
}

func TestModuleVectorsRequireRepeatedStubsAndRAMPointer(t *testing.T) {
	for _, romPointer := range []bool{false, true} {
		cart := moduleVectorCartridge()
		if romPointer {
			copy(cart.PRG[0xe100:], []byte{0x6c, 0, 0xe3})
			copy(cart.PRG[0xe300:], []byte{3, 0xe1})
		} else {
			cart.PRG[0xe106] = 0xea
		}

		app, _, _ := disassembleBanked(t, cart, "ca65", false)
		assert.Equal(t, "lda #$42", app.PRG[7].Offsets[0x200].Code)
		assert.Empty(t, app.PRG[7].Offsets[0x210].Code)
	}
}

func TestModuleVectorsRequireTheSameBankSelector(t *testing.T) {
	cart := moduleVectorCartridge()
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x8d, 0, 0xa0,
		0xa9, 3, 0x85, 0x13, 0xa9, 0xe1, 0x85, 0x14,
		0x20, 0, 0xe1, 0x60,
	})
	copy(cart.PRG[0xe100:], []byte{0x6c, 0x13, 0, 0x4c, 0, 0x80, 0x4c, 0x10, 0x80})
	copy(cart.PRG[0:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0x10:], []byte{0xa9, 0x43, 0x60})
	app, _, _ := disassembleBanked(t, cart, "ca65", false)
	assert.Equal(t, "lda #$42", app.PRG[0].Offsets[0].Code)
	assert.Empty(t, app.PRG[0].Offsets[0x10].Code)
}

func TestGuessedModuleDispatcherDoesNotDeclareOtherEntries(t *testing.T) {
	cart := moduleVectorCartridge()
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 3, 0x85, 0x13, 0xa9, 0x80, 0x85, 0x14,
		0xa5, 0x10, 0x8d, 0, 0xa0, 0x20, 0, 0x80, 0x60,
	})
	copy(cart.PRG[0:], []byte{0x6c, 0x13, 0, 0x4c, 0, 0x81, 0x4c, 0x10, 0x81})
	copy(cart.PRG[0x100:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0x110:], []byte{0xa9, 0x43, 0x60})
	app, _, _ := disassembleBanked(t, cart, "ca65", false)
	assert.Equal(t, "lda #$42", app.PRG[0].Offsets[0x100].Code)
	assert.Empty(t, app.PRG[0].Offsets[0x110].Code)
}

func moduleVectorCartridge() *cartridge.Cartridge {
	cart := cartridge.New()
	cart.Mapper = 9
	cart.PRG = make([]byte, 0x10000)
	cart.CHR = nil
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 3, 0x85, 0x13, 0xa9, 0xe1, 0x85, 0x14,
		0x20, 0, 0xe1, 0x60,
	})
	copy(cart.PRG[0xe100:], []byte{0x6c, 0x13, 0, 0x4c, 0, 0xe2, 0x4c, 0x10, 0xe2})
	copy(cart.PRG[0xe200:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xe210:], []byte{0xa9, 0x43, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
