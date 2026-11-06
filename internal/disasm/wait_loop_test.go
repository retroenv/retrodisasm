package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestWaitLoopReturn checks a function that waits in a jump to itself. When
// the function saves the stack pointer in RAM, an interrupt handler can
// return to its caller. The caller then selects the bank from RAM and calls
// code in it. Only the exploration knows the RAM value. A wait without a
// saved stack pointer does not continue at the caller. Then the analysis
// guesses the bank of the call, and other banks also hold code.
func TestWaitLoopReturn(t *testing.T) {
	for _, saves := range []bool{true, false} {
		t.Run(fmt.Sprintf("saves stack %v", saves), func(t *testing.T) {
			dis := newNESTestProgram(t, waitLoopCartridge(saves))
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, "lda #$42", app.PRG[1].Offsets[0].Code)
			assert.Equal(t, !saves, app.PRG[0].Offsets[0].Code == "lda #$43")
		})
	}
}

// waitLoopCartridge returns the cartridge of TestWaitLoopReturn.
func waitLoopCartridge(saves bool) *cartridge.Cartridge {
	cart := newBankedCartridge(uxromMapper)
	copy(cart.PRG[0xc000:], []byte{
		0xa9, 0x01, 0x85, 0x20, // lda #1, sta $20
		0x20, 0x00, 0xc1, // jsr $C100
		0xa5, 0x20, 0x8d, 0x00, 0xc0, // lda $20, sta $C000
		0x20, 0x00, 0x80, // jsr $8000
		0x4c, 0x0f, 0xc0, // jmp to itself
	})
	wait := []byte{0xea, 0xea, 0xea} // nop, nop, nop
	if saves {
		wait = []byte{0xba, 0x86, 0x10} // tsx, stx $10
	}
	copy(cart.PRG[0xc100:], wait)
	copy(cart.PRG[0xc103:], []byte{0x4c, 0x03, 0xc1}) // jmp to itself
	copy(cart.PRG[0x0000:], []byte{0xa9, 0x43, 0x60}) // lda #$43, rts
	copy(cart.PRG[0x4000:], []byte{0xa9, 0x42, 0x60}) // lda #$42, rts
	copy(cart.PRG[0x8000:], []byte{0xa9, 0x43, 0x60}) // lda #$43, rts
	copy(cart.PRG[0xc0f0:], []byte{0x40})             // rti
	copy(cart.PRG[0xfffa:], []byte{0xf0, 0xc0, 0x00, 0xc0, 0xf0, 0xc0})

	return cart
}
