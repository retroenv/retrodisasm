package disasm

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// TestRAMInterruptJumpStub checks an interrupt vector that points to a JMP
// instruction in RAM. The program stores the JMP opcode and the target word
// in separate code paths, so that no single path knows all three bytes.
func TestRAMInterruptJumpStub(t *testing.T) {
	for _, test := range []struct {
		name   string
		opcode byte // stored at the vector entry
		entry  uint16
		vector uint16
		want   bool
	}{
		{
			name:   "NMI jump",
			opcode: 0x4c,
			entry:  0x7fd,
			vector: 0xfffa,
			want:   true,
		},
		{
			name:   "IRQ jump",
			opcode: 0x4c,
			entry:  0x7fd,
			vector: 0xfffe,
			want:   true,
		},
		{
			name:   "RAM mirror",
			opcode: 0x4c,
			entry:  0xffd,
			vector: 0xfffa,
			want:   true,
		},
		{
			name:   "return instead of jump",
			opcode: 0x40,
			entry:  0x7fd,
			vector: 0xfffa,
		},
		{
			name:   "vector before the stub",
			opcode: 0x4c,
			entry:  0x7fc,
			vector: 0xfffa,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := newBankedCartridge(mmc2Mapper)
			copy(cart.PRG[0xe000:], []byte{
				0x20, 0x40, 0xe0, // jsr $E040
				0xa6, 0x10, // ldx $10
				0x9d, 0, 7, // sta $0700,X
				0xa9, test.opcode, 0x8d, 0xfd, 7, // lda #opcode, sta $07FD
				0x4c, 0x0d, 0xe0, // jmp to itself
			})
			copy(cart.PRG[0xe040:], []byte{0xa9, 0, 0x8d, 0xfe, 7, 0xa9, 0xe1, 0x8d, 0xff, 7, 0x60})
			copy(cart.PRG[0xe100:], []byte{0xe8, 0x40})
			copy(cart.PRG[0xfffa:], []byte{0x80, 0xe0, 0, 0xe0, 0x80, 0xe0})
			copy(cart.PRG[0xe080:], []byte{0x40})
			copy(cart.PRG[test.vector:], []byte{byte(test.entry), byte(test.entry >> 8)})
			dis := newNESTestProgram(t, cart)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			bank := app.PRG[7]
			assert.Equal(t, "lda #$E1", bank.Offsets[0x45].Code)
			assert.Equal(t, test.want, bank.Offsets[0x100].Code == "inx")
		})
	}
}
