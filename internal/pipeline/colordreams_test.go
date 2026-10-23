package pipeline

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestColorDreamsBankSwitchOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			for bank := 1; bank < 4; bank++ {
				t.Run(fmt.Sprintf("%s/%t/%d", format, split, bank), func(t *testing.T) {
					cart := cartridge.New()
					cart.Mapper = 11
					cart.PRG = make([]byte, 0x20000)
					cart.CHR = nil
					// CHR and lockout bits do not select PRG banks.
					copy(cart.PRG, []byte{0xa9, 0xfc | byte(bank), 0x8d, 0, 0x90})
					cart.PRG[0x1000] = 0xff
					copy(cart.PRG[bank*0x8000+5:], []byte{0xa9, 0x42, 0x60})
					copy(cart.PRG[0x7ffc:], []byte{0, 0x80})
					app, opts, _ := disassembleBanked(t, cart, format, split)
					assert.Len(t, app.PRG, 4)
					assert.Equal(t, "lda #$42", app.PRG[bank].Offsets[5].Code)
					for _, other := range app.PRG {
						assert.True(t, other.HasVectors)
						if other.ID != bank {
							assert.Equal(t, "", other.Offsets[5].Code)
						}
					}
					verifyBankedOutput(t, format, opts, cart, app)
				})
			}
		}
	}
}

func TestColorDreamsSubmapperBankSwitch(t *testing.T) {
	for _, submapper := range []byte{1, 2} {
		t.Run(strconv.Itoa(int(submapper)), func(t *testing.T) {
			cart := cartridge.New()
			cart.Mapper = 11
			cart.NES2 = &cartridge.NES2Metadata{Submapper: submapper}
			cart.PRG = make([]byte, 0x20000)
			cart.CHR = nil
			copy(cart.PRG, []byte{0xa9, 3, 0x8d, 0, 0x90})
			cart.PRG[0x1000] = 1
			copy(cart.PRG[0x8005:], []byte{0xa9, 0x11, 0x60})
			copy(cart.PRG[0x18005:], []byte{0xa9, 0x33, 0x60})
			copy(cart.PRG[0x7ffc:], []byte{0, 0x80})
			app, opts, _ := disassembleBanked(t, cart, "ca65", false)
			if submapper == 1 {
				assert.Equal(t, "lda #$33", app.PRG[3].Offsets[5].Code)
				assert.Equal(t, "", app.PRG[1].Offsets[5].Code)
			} else {
				assert.Equal(t, "lda #$11", app.PRG[1].Offsets[5].Code)
				assert.Equal(t, "", app.PRG[3].Offsets[5].Code)
			}
			verifyBankedOutput(t, "ca65", opts, cart, app)
		})
	}
}
