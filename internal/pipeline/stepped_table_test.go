package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestSteppedJumpTableOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := steppedTableCartridge(true)
				app, opts, _ := disassembleBanked(t, cart, format, split)
				for _, target := range []int{0x200, 0x210} {
					assert.True(t, app.PRG[0].Offsets[target].IsType(program.CodeOffset))
				}
				assert.False(t, app.PRG[0].Offsets[0x220].IsType(program.CodeOffset))
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func TestSteppedJumpTableRequiresAlignment(t *testing.T) {
	cart := steppedTableCartridge(false)
	app, _, _ := disassembleBanked(t, cart, "ca65", false)
	for _, target := range []int{0x200, 0x210, 0x220} {
		assert.False(t, app.PRG[0].Offsets[target].IsType(program.CodeOffset))
	}
}

func steppedTableCartridge(aligned bool) *cartridge.Cartridge {
	cart := cartridge.New()
	cart.Mapper = 79
	cart.PRG = make([]byte, 0x8000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG[0x100:], []byte{0x82, 0, 0x82, 0x10, 0, 0, 0x82, 0x20})
	code := []byte{0xad, 0x16, 0x40}
	if aligned {
		code = append(code, 0x0a)
	}
	code = append(code, 0xaa,
		0xbd, 0, 0x81, 0x85, 0x41, 0xe8,
		0xbd, 0, 0x81, 0x85, 0x40, 0x6c, 0x40, 0)
	copy(cart.PRG[0x108:], code)
	for _, target := range []int{0x200, 0x210, 0x220} {
		copy(cart.PRG[target:], []byte{0xa9, 1, 0x60})
	}
	copy(cart.PRG[0x7ffc:], []byte{8, 0x81})
	return cart
}
