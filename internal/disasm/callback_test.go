package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInterruptCallbackStoredByMain(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// Main supplies the pointer. NMI starts with a separate RAM state.
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x85, 0x19, 0xa9, 0xe1, 0x85, 0x1a, 0x4c, 8, 0xe0})
	copy(cart.PRG[0xe080:], []byte{0xa9, 0xe0, 0x48, 0xa9, 0x88, 0x48, 0x6c, 0x19, 0, 0x40})
	cart.PRG[0xe100] = 0x60
	copy(cart.PRG[0xfffa:], []byte{0x80, 0xe0, 0, 0xe0, 0x89, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "rti", app.PRG[7].Offsets[0x89].Code)
	assert.Equal(t, "rts", app.PRG[7].Offsets[0x100].Code)
}

func TestStaticLiteralCallbackWithoutBanking(t *testing.T) {
	cart := &cartridge.Cartridge{
		PRG: make([]byte, 0x8000),
	}
	code := []byte{0xa9, 0x10, 0x85, 0, 0xa9, 0x80, 0x85, 1, 0x6c, 0, 0}
	copy(cart.PRG[0x10:], []byte{0xe8, 0x4c, 0x10, 0x80})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "inx", app.PRG[0].Offsets[0x10].Code)
}

func TestStackedSplitCallKeepsTargets(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// This is a shared data pointer. Its table supplies both target bytes
	// immediately before the software call pushes its return address.
	copy(cart.PRG[0xe000:], []byte{
		0xa6, 0x10, 0xb1, 0x19,
		0xbd, 0, 0xe2, 0x85, 0x19, 0xbd, 2, 0xe2, 0x85, 0x1a,
		0xa9, 0xe0, 0x48, 0xa9, 0x16, 0x48, 0x6c, 0x19, 0, 0x40,
	})
	copy(cart.PRG[0xe200:], []byte{0, 0x10, 0xe3, 0xe3})
	cart.PRG[0xe300], cart.PRG[0xe310] = 0x60, 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "rti", app.PRG[7].Offsets[0x17].Code)
	assert.Equal(t, "rts", app.PRG[7].Offsets[0x300].Code)
	assert.Equal(t, "rts", app.PRG[7].Offsets[0x310].Code)
}

func TestCallbackPointerBytes(t *testing.T) {
	for _, test := range []struct {
		name      string
		low, high uint16
		pointer   uint16
		keep      bool
	}{
		{name: "zero page", low: 0x19, high: 0x1a, pointer: 0x19, keep: true},
		{name: "RAM mirrors", low: 0x819, high: 0x101a, pointer: 0x1819, keep: true},
		{name: "page wrap", low: 0x2ff, high: 0x200, pointer: 0xaff, keep: true},
		{name: "cartridge RAM", low: 0x6019, high: 0x601a, pointer: 0x6019, keep: true},
		{name: "wrong high byte", low: 0x19, high: 0x1b, pointer: 0x19},
		{name: "no page wrap", low: 0x2ff, high: 0x300, pointer: 0x2ff},
		{name: "I/O", low: 0x2000, high: 0x2001, pointer: 0x2000},
	} {
		for _, highFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/high-first=%t", test.name, highFirst), func(t *testing.T) {
				cart := &cartridge.Cartridge{
					Mapper: 9,
					PRG:    make([]byte, 0x10000),
					RAM:    1,
				}
				low := []byte{0xa2, 0, 0x8e, byte(test.low), byte(test.low >> 8)}
				high := []byte{0xa0, 0xe1, 0x8c, byte(test.high), byte(test.high >> 8)}
				if highFirst {
					low, high = high, low
				}
				copy(cart.PRG[0xe000:], append(append(low, high...), 0x4c, 10, 0xe0))
				copy(cart.PRG[0xe080:], []byte{0x6c, byte(test.pointer), byte(test.pointer >> 8)})
				cart.PRG[0xe100] = 0x60
				copy(cart.PRG[0xfffa:], []byte{0x80, 0xe0, 0, 0xe0, 0x80, 0xe0})
				dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				assert.Equal(t, test.keep, app.PRG[7].Offsets[0x100].Code == "rts")
			})
		}
	}
}

func TestCallbackRequiresAnIndirectUse(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x85, 0x19, 0xa9, 0xe1, 0x85, 0x1a, 0x4c, 8, 0xe0})
	cart.PRG[0xe100] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "", app.PRG[7].Offsets[0x100].Code)
}

func TestCallbackExcludesSharedDataPointers(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// Main reads a data byte that has the RTS encoding. NMI reuses the
	// pointer for a different address. Only its local target is code.
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x19, 0xa9, 0xe1, 0x85, 0x1a,
		0xa0, 0, 0xb1, 0x19, 0x4c, 12, 0xe0,
	})
	copy(cart.PRG[0xe080:], []byte{0xa9, 0, 0x85, 0x19, 0xa9, 0xe2, 0x85, 0x1a, 0x6c, 0x19, 0})
	cart.PRG[0xe100], cart.PRG[0xe200] = 0x60, 0x40
	copy(cart.PRG[0xfffa:], []byte{0x80, 0xe0, 0, 0xe0, 0x80, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "", app.PRG[7].Offsets[0x100].Code)
	assert.Equal(t, "rti", app.PRG[7].Offsets[0x200].Code)
}

func TestCallbackDoesNotSplitKnownInstruction(t *testing.T) {
	for _, target := range []uint16{0xe101, 0xe200} {
		t.Run(fmt.Sprintf("target=%04x", target), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			// The RAM pair can also hold data. Its value points at an operand that
			// is a valid RTS opcode. A known call owns the complete LDA instruction.
			copy(cart.PRG[0xe000:], []byte{
				0xa9, byte(target), 0x85, 0x19, 0xa9, byte(target >> 8), 0x85, 0x1a,
				0x20, 0, 0xe1, 0x4c, 11, 0xe0,
			})
			copy(cart.PRG[0xe080:], []byte{0x6c, 0x19, 0})
			copy(cart.PRG[0xe100:], []byte{0xa9, 0x60, 0x60})
			copy(cart.PRG[0xe200:], []byte{0x4c, 1, 0xe1})
			copy(cart.PRG[0xfffa:], []byte{0x80, 0xe0, 0, 0xe0, 0x80, 0xe0})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, "lda #$60", app.PRG[7].Offsets[0x100].Code)
			assert.Equal(t, "", app.PRG[7].Offsets[0x101].Code)
		})
	}
}
