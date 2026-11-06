package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// switchHelper is at $F000. It pulls the return address into $16/$17. The
// inline data after the call holds a 16-bit record count, the records, and a
// default target. Each record holds a 16-bit value and a target. The helper
// compares the value with $12/$13 and jumps through $14/$15.
var switchHelper = []byte{
	0x68, 0x85, 0x16, 0x68, 0x85, 0x17, // pla, sta $16, pla, sta $17
	0xa0, 0x01, 0xb1, 0x16, 0xc8, 0xaa, // ldy #1, lda ($16),y, iny, tax
	0xb1, 0x16, 0xc8, 0x85, 0x15, // lda ($16),y, iny, sta $15
	0xca, 0xe0, 0xff, 0xd0, 0x08, // loop: dex, cpx #$FF, bne compare
	0xc6, 0x15, 0xa5, 0x15, 0xc9, 0xff, 0xf0, 0x17, // dec $15, lda $15, cmp #$FF, beq target
	0xb1, 0x16, 0xc8, 0xc5, 0x12, 0xd0, 0x0a, // compare: lda ($16),y, iny, cmp $12, bne skip
	0xb1, 0x16, 0xc8, 0xc5, 0x13, 0xd0, 0x04, // lda ($16),y, iny, cmp $13, bne skip target
	0x4c, 0x35, 0xf0, // jmp target
	0xc8,                         // skip: iny
	0xc8, 0xc8, 0x4c, 0x11, 0xf0, // skip target: iny, iny, jmp loop
	0xb1, 0x16, 0x85, 0x14, 0xc8, 0xb1, 0x16, 0x85, 0x15, // target: lda ($16),y, sta $14, ...
	0x6c, 0x14, 0x00, // jmp ($14)
}

// TestInlineSwitchHelper checks a call to a helper that selects a target
// from inline records. The helper reads the records in a loop and does not
// return to the call. Each loop iteration must keep its known read index.
func TestInlineSwitchHelper(t *testing.T) {
	for _, records := range []int{1, 2, 12, 40} {
		t.Run(fmt.Sprintf("%d records", records), func(t *testing.T) {
			cart := newBankedCartridge(mmc2Mapper)
			writeSwitchProgram(cart.PRG[0xe000:], 0xe000, records)
			dis := newNESTestProgram(t, cart)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			bank := app.PRG[7]
			assert.Equal(t, "jsr _func_f000_bank7_atf000", bank.Offsets[8].Code)
			assertSwitchProgram(t, bank, records)
		})
	}
}

// TestInlineSwitchHelperStatic checks the static analysis of a switch call in
// a program with one mapper state.
func TestInlineSwitchHelperStatic(t *testing.T) {
	for _, records := range []int{1, 14, 40} {
		t.Run(fmt.Sprintf("%d records", records), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
			}
			writeSwitchProgram(cart.PRG, 0x8000, records)
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assertSwitchProgram(t, app.PRG[0], records)
		})
	}
}

// writeSwitchProgram writes a switch call at the base address, its targets,
// the helper at $F000, and the vectors. rom holds the CPU addresses from the
// base address to $FFFF.
func writeSwitchProgram(rom []byte, base uint16, records int) {
	code := []byte{
		0xa5, 0x10, 0x85, 0x12, 0xa9, 0, 0x85, 0x13, // lda $10, sta $12, lda #0, sta $13
		0x20, 0, 0xf0, // jsr $F000
		byte(records), 0,
	}
	// The last target is the default target.
	for i := range records + 1 {
		target := base + 0x100 + uint16(i*8)
		if i < records {
			code = append(code, byte(i), 0)
		}
		code = append(code, byte(target), byte(target>>8))
		copy(rom[target-base:], []byte{0xa9, byte(i), 0x4c, byte(target + 2), byte(target >> 8)})
	}
	copy(rom, code)
	copy(rom[0xf000-base:], switchHelper)
	interrupt := base + 0xf0
	rom[interrupt-base] = 0x40
	copy(rom[0xfffa-base:], []byte{
		byte(interrupt), byte(interrupt >> 8),
		byte(base), byte(base >> 8),
		byte(interrupt), byte(interrupt >> 8),
	})
}

// assertSwitchProgram checks that the inline data is not code and that each
// target is code.
func assertSwitchProgram(t *testing.T, bank *program.PRGBank, records int) {
	t.Helper()
	assert.Equal(t, "", bank.Offsets[0x0b].Code)
	for i := range records + 1 {
		assert.Equal(t, fmt.Sprintf("lda #$%02X", i), bank.Offsets[0x100+i*8].Code, "target %d", i)
	}
}
