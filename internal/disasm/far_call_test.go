package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

const farCallTargets = 10

// TestFarCallTargets checks a far-call helper that more call sites use than
// the exploration keeps exact CPU inputs for. Each call site loads a record
// index into X. The helper copies the target address of the record to a RAM
// pointer, selects the bank of the record, and calls a helper that jumps
// through the pointer. Each target must be code.
func TestFarCallTargets(t *testing.T) {
	dis := newNESTestProgram(t, farCallCartridge())
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	for index := range farCallTargets {
		offset := 0x10 + 0x10*index
		assert.Equal(t, fmt.Sprintf("lda #$%02X", index), app.PRG[1].Offsets[offset].Code)
	}
}

// farCallCartridge returns the cartridge of TestFarCallTargets.
func farCallCartridge() *cartridge.Cartridge {
	cart := newBankedCartridge(uxromMapper)
	code := cart.PRG[0xc000:0xc000]
	for index := range farCallTargets {
		code = append(code, 0xa2, byte(3*index), 0x20, 0x00, 0xc1) // ldx #index*3, jsr $C100
	}
	jump := 0xc000 + len(code)
	code = append(code, 0x4c, byte(jump), byte(jump>>8)) // jmp to itself
	copy(cart.PRG[0xc000:], code)
	copy(cart.PRG[0xc100:], []byte{
		0xbd, 0x00, 0xc2, 0x8d, 0x53, 0x03, // lda $C200,X, sta $0353
		0xbd, 0x01, 0xc2, 0x8d, 0x54, 0x03, // lda $C201,X, sta $0354
		0xbd, 0x02, 0xc2, 0x8d, 0x00, 0xc0, // lda $C202,X, sta $C000
		0x20, 0x80, 0xc1, // jsr $C180
		0x60, // rts
	})
	copy(cart.PRG[0xc180:], []byte{0x6c, 0x53, 0x03}) // jmp ($0353)
	for index := range farCallTargets {
		target := 0x8010 + 0x10*index
		copy(cart.PRG[0xc200+3*index:], []byte{byte(target), byte(target >> 8), 1})
		copy(cart.PRG[0x4000+target-0x8000:], []byte{0xa9, byte(index), 0x60}) // lda #index, rts
	}
	copy(cart.PRG[0xc0f0:], []byte{0x40})                               // rti
	copy(cart.PRG[0xfffa:], []byte{0xf0, 0xc0, 0x00, 0xc0, 0xf0, 0xc0}) // vectors

	return cart
}
