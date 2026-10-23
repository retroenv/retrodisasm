package pipeline

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestMMC2AndMMC4BankSwitchOutput(t *testing.T) {
	for _, id := range []uint16{9, 10} {
		for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
			for _, split := range []bool{false, true} {
				name := strconv.Itoa(int(id)) + "/" + format + "/" + strconv.FormatBool(split)
				t.Run(name, func(t *testing.T) {
					cart := latchCartridge(id)
					app, opts, _ := disassembleBanked(t, cart, format, split)
					assert.Equal(t, "lda #$02", app.PRG[1].Offsets[0].Code)
					assert.Equal(t, "rts", app.PRG[2].Offsets[5].Code)
					assert.Equal(t, "lda #$42", app.PRG[2].Offsets[0].Code)
					for index, bank := range app.PRG {
						assert.Equal(t, index == len(app.PRG)-1, bank.HasVectors)
						var data []byte
						for _, info := range bank.Offsets {
							data = append(data, info.Data...)
						}
						end := bank.ROMOffset + len(bank.Offsets)
						assert.Equal(t, cart.PRG[bank.ROMOffset:end], data)
					}
					if id == 9 {
						for _, index := range []int{13, 14} {
							assert.True(t, app.PRG[index].Offsets[0x100].IsType(program.CodeOffset))
						}
					}
					t.Run("reassembly", func(t *testing.T) {
						verifyBankedOutput(t, format, opts, cart, app)
					})
				})
			}
		}
	}
}

func latchCartridge(id uint16) *cartridge.Cartridge {
	cart := cartridge.New()
	cart.Mapper = id
	cart.PRG = make([]byte, 0x20000)
	cart.CHR = nil
	bankSize := 0x2000
	if id == 10 {
		bankSize = 0x4000
	}
	// The write changes the bank that holds the next instruction.
	copy(cart.PRG[bankSize:], []byte{0xa9, 2, 0x8d, 0xff, 0xaf})
	copy(cart.PRG[2*bankSize:], []byte{0xa9, 0x42, 0x60, 0, 0, 0x60})
	reset := []byte{
		0xa9, 1, 0x8d, 0, 0xa0,
		0x20, 0, 0x80, 0x20, 0, 0x80,
	}
	if id == 9 {
		reset = append(reset, 0x20, 0, 0xa1, 0x20, 0, 0xc1)
		cart.PRG[0x1a100] = 0x60
		cart.PRG[0x1c100] = 0x60
	}
	reset = append(reset, 0x40)
	copy(cart.PRG[0x1e100:], reset)
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xe1, 0, 0})
	return cart
}
