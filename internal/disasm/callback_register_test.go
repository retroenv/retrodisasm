package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestRegisterArgumentCallback checks a helper that stores a word from two
// registers. The interrupt handler jumps through the stored word. Only the
// two immediate loads of the caller supply the target.
//
//nolint:funlen // The test table has one field on each line.
func TestRegisterArgumentCallback(t *testing.T) {
	for _, test := range []struct {
		name     string
		loads    []byte // two immediate loads of the target $8020
		transfer byte
		helper   []byte
		keep     bool
	}{
		{
			name:     "X and Y with jump",
			loads:    []byte{0xa2, 0x20, 0xa0, 0x80},
			transfer: 0x4c,
			helper:   []byte{0x86, 0x19, 0x84, 0x1a},
			keep:     true,
		},
		{
			name:     "A and X with call",
			loads:    []byte{0xa9, 0x20, 0xa2, 0x80},
			transfer: 0x20,
			helper:   []byte{0x85, 0x19, 0x86, 0x1a},
			keep:     true,
		},
		{
			name:     "high byte stored first",
			loads:    []byte{0xa0, 0x80, 0xa2, 0x20},
			transfer: 0x4c,
			helper:   []byte{0x84, 0x1a, 0x86, 0x19},
			keep:     true,
		},
		{
			name:     "absolute stores",
			loads:    []byte{0xa2, 0x20, 0xa0, 0x80},
			transfer: 0x4c,
			helper:   []byte{0x8e, 0x19, 0, 0x8c, 0x1a, 0},
			keep:     true,
		},
		{
			name:     "helper changes a register",
			loads:    []byte{0xa2, 0x20, 0xa0, 0x80},
			transfer: 0x4c,
			helper:   []byte{0xe8, 0x86, 0x19, 0x84, 0x1a},
		},
		{
			name:     "helper stores another register",
			loads:    []byte{0xa2, 0x20, 0xa0, 0x80},
			transfer: 0x4c,
			helper:   []byte{0x85, 0x19, 0x84, 0x1a},
		},
		{
			name:     "same register loaded twice",
			loads:    []byte{0xa2, 0x20, 0xa2, 0x80},
			transfer: 0x4c,
			helper:   []byte{0x86, 0x19, 0x86, 0x1a},
		},
		{
			name:     "other pointer",
			loads:    []byte{0xa2, 0x20, 0xa0, 0x80},
			transfer: 0x4c,
			helper:   []byte{0x86, 0x29, 0x84, 0x2a},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
			}
			code := append([]byte{}, test.loads...)
			code = append(code, test.transfer, 0x40, 0x80, 0x4c, 7, 0x80)
			copy(cart.PRG[0x20:], []byte{0xe8, 0x40})
			copy(cart.PRG[0x40:], test.helper)
			wait := 0x40 + len(test.helper)
			copy(cart.PRG[wait:], []byte{0x4c, byte(0x8000 + wait), byte((0x8000 + wait) >> 8)})
			copy(cart.PRG[0x80:], []byte{0x6c, 0x19, 0})
			copy(cart.PRG[0x7ffa:], []byte{0x80, 0x80, 0, 0x80, 0x80, 0x80})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, test.keep, app.PRG[0].Offsets[0x20].Code == "inx")
		})
	}
}

// TestRegisterArgumentCallbackEntries checks loads that a jump from a later
// code context reaches. A branch to the second load can supply another value
// in the first register, so that the loads do not prove the stored word.
func TestRegisterArgumentCallbackEntries(t *testing.T) {
	for _, test := range []struct {
		name  string
		reset []byte
		keep  bool
	}{
		{
			name:  "jump from later context",
			reset: []byte{0x4c, 0x10, 0x80},
			keep:  true,
		},
		{
			name:  "branch to second load",
			reset: []byte{0xf0, 0xe0, 0x4c, 0x10, 0x80},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
			}
			copy(cart.PRG[0x10:], []byte{0xa2, 0x20, 0xa0, 0x80, 0x4c, 0x40, 0x80})
			copy(cart.PRG[0x20:], []byte{0xe8, 0x40})
			copy(cart.PRG[0x30:], test.reset)
			copy(cart.PRG[0x40:], []byte{0x86, 0x19, 0x84, 0x1a, 0x4c, 0x44, 0x80})
			copy(cart.PRG[0x80:], []byte{0x6c, 0x19, 0})
			copy(cart.PRG[0x7ffa:], []byte{0x80, 0x80, 0x30, 0x80, 0x80, 0x80})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, "ldx #$20", app.PRG[0].Offsets[0x10].Code)
			assert.Equal(t, test.keep, app.PRG[0].Offsets[0x20].Code == "inx")
		})
	}
}

// TestRegisterArgumentCallbackChain checks a chain of continuations in a
// banked program. Each continuation supplies the next one. The chain has more
// callers than the exploration keeps as separate CPU input variants.
func TestRegisterArgumentCallbackChain(t *testing.T) {
	const callers = 10
	cart := newBankedCartridge(mmc2Mapper)
	code := make([]byte, 0, callers*8+1)
	for i := range callers {
		continuation := 0xe000 + uint16(i*8) + 7
		code = append(code, 0xa2, byte(continuation), 0xa0, byte(continuation>>8), 0x4c, 0, 0xe4, 0xe8)
	}
	code = append(code, 0x40)
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0xe400:], []byte{0x86, 0x19, 0x84, 0x1a, 0x4c, 4, 0xe4})
	copy(cart.PRG[0xe480:], []byte{0x6c, 0x19, 0})
	copy(cart.PRG[0xfffa:], []byte{0x80, 0xe4, 0, 0xe0, 0x80, 0xe4})
	dis := newNESTestProgram(t, cart)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[7]
	for i := range callers {
		assert.Equal(t, "inx", bank.Offsets[i*8+7].Code)
	}
	assert.Equal(t, "rti", bank.Offsets[callers*8].Code)
}
