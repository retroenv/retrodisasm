package disasm

import (
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestViewCallbackTarget checks a RAM pointer that code in one bank stores
// and code in another bank uses. The NMI handler stores the target with bank
// 0 selected. The main code jumps through the pointer with bank 1 selected,
// and the exploration does not know the pointer value there. A jump after a
// local store of the pointer does not use the stores of other banks. A
// pointer that indirect data accesses also use does not connect banks.
func TestViewCallbackTarget(t *testing.T) {
	for _, test := range []struct {
		name   string
		target uint16
		local  bool
		data   bool
		want   bool
	}{
		{
			name:   "target in the fixed bank",
			target: 0xc020,
			want:   true,
		},
		{
			name:   "target in the switched bank",
			target: 0x8020,
		},
		{
			name:   "jump after a local store",
			target: 0xc020,
			local:  true,
		},
		{
			name:   "shared data pointer",
			target: 0xc020,
			data:   true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart, jump := viewCallbackCartridge(test.target, test.local, test.data)
			dis := newNESTestProgram(t, cart)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.True(t, strings.HasPrefix(app.PRG[1].Offsets[jump].Code, "jmp ("))
			assert.Equal(t, test.want, app.PRG[3].Offsets[0x20].Code == "lda #$42")
			assert.Equal(t, test.local, app.PRG[3].Offsets[0x30].Code == "lda #$43")
			assert.Equal(t, "", app.PRG[1].Offsets[0x20].Code)
		})
	}
}

// viewCallbackCartridge returns the cartridge of TestViewCallbackTarget and
// the offset of the indirect jump in bank 1.
func viewCallbackCartridge(target uint16, local, data bool) (*cartridge.Cartridge, int) {
	cart := newBankedCartridge(uxromMapper)
	pointer := byte(0x03)
	if data {
		pointer = 0x00
	}
	copy(cart.PRG[0x0000:], []byte{
		0xa9, byte(target), 0x8d, 0x00, pointer, // lda #<target, sta pointer
		0xa9, byte(target >> 8), 0x8d, 0x01, pointer, // lda #>target, sta pointer+1
		0x60, // rts
	})
	jump := 0
	if data {
		copy(cart.PRG[0x4000:], []byte{0xb1, 0x00}) // lda ($00),Y
		jump = 2
	}
	if local {
		copy(cart.PRG[0x4000:], []byte{
			0xa9, 0x30, 0x8d, 0x00, 0x03, // lda #$30, sta $0300
			0xa9, 0xc0, 0x8d, 0x01, 0x03, // lda #$C0, sta $0301
		})
		jump = 10
	}
	copy(cart.PRG[0x4000+jump:], []byte{0x6c, 0x00, pointer}) // jmp (pointer)
	copy(cart.PRG[0x4020:], []byte{0xa9, 0x77, 0x60})
	copy(cart.PRG[0xc000:], []byte{
		0xa9, 0x01, 0x8d, 0x00, 0xc0, // lda #1, sta $C000
		0x20, 0x00, 0x80, // jsr $8000
		0x4c, 0x08, 0xc0, // jmp to itself
	})
	copy(cart.PRG[0xc010:], []byte{
		0xa9, 0x00, 0x8d, 0x00, 0xc0, // lda #0, sta $C000
		0x20, 0x00, 0x80, // jsr $8000
		0x40, // rti
	})
	copy(cart.PRG[0xc020:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xc030:], []byte{0xa9, 0x43, 0x60})
	copy(cart.PRG[0xfffa:], []byte{0x10, 0xc0, 0x00, 0xc0, 0x18, 0xc0})

	return cart, jump
}
