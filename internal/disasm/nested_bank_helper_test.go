package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

const nestedBankCalls = 10

// TestNestedBankHelperTargets checks a helper that calculates the bank from A
// and calls a bank helper to select it. More call sites use the helper than
// the exploration keeps exact CPU inputs for. Each call site then calls code
// in the selected bank. The other banks hold code at the same address that
// no call site selects.
func TestNestedBankHelperTargets(t *testing.T) {
	dis := newNESTestProgram(t, nestedBankCartridge())
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	for index := range nestedBankCalls {
		offset := 0x10 * index
		for bank := range 3 {
			code := app.PRG[bank].Offsets[offset].Code
			if bank == index%3 {
				assert.Equal(t, fmt.Sprintf("lda #$%02X", index), code)
			} else {
				assert.Equal(t, "", code, fmt.Sprintf("call %d, bank %d", index, bank))
			}
		}
	}
}

// nestedBankCartridge returns the cartridge of TestNestedBankHelperTargets.
func nestedBankCartridge() *cartridge.Cartridge {
	cart := newBankedCartridge(uxromMapper)
	code := make([]byte, 0, 8*nestedBankCalls+3)
	for index := range nestedBankCalls {
		target := 0x8000 + 0x10*index
		code = append(code,
			0xa9, byte(index%3), // lda #bank
			0x20, 0x00, 0xc1, // jsr $C100
			0x20, byte(target), byte(target>>8), // jsr target
		)
		for bank := range 3 {
			value := byte(0xee)
			if bank == index%3 {
				value = byte(index)
			}
			copy(cart.PRG[bank*0x4000+0x10*index:], []byte{0xa9, value, 0x60}) // lda #value, rts
		}
	}
	end := 0xc000 + len(code)
	code = append(code, 0x4c, byte(end), byte(end>>8)) // jmp to itself
	copy(cart.PRG[0xc000:], code)
	copy(cart.PRG[0xc100:], []byte{
		0x29, 0x03, // and #3
		0x20, 0x80, 0xc1, // jsr $C180
		0x60, // rts
	})
	copy(cart.PRG[0xc180:], []byte{
		0xaa,             // tax
		0xbd, 0xf0, 0xc1, // lda $C1F0,X
		0x9d, 0xf0, 0xc1, // sta $C1F0,X
		0x60, // rts
	})
	copy(cart.PRG[0xc1f0:], []byte{0, 1, 2, 3})
	copy(cart.PRG[0xc0f0:], []byte{0x40})                               // rti
	copy(cart.PRG[0xfffa:], []byte{0xf0, 0xc0, 0x00, 0xc0, 0xf0, 0xc0}) // vectors

	return cart
}
