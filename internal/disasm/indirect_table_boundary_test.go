package disasm

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// A resolved callback in fixed ROM must stop heuristic pointer-table growth.
func TestIndirectTargetStopsPointerTable(t *testing.T) {
	for _, test := range []struct {
		name      string
		callback  bool
		knownBank bool
	}{
		{
			name:     "guessed source with fixed target",
			callback: true,
		},
		{
			name:      "known source with fixed target",
			callback:  true,
			knownBank: true,
		},
		{
			name: "JMP bytes without callback evidence",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := indirectTableBoundaryCart(test.callback, test.knownBank)
			dis := newNESTestProgram(t, cart)
			if test.knownBank {
				checkIndirectKnownSource(t, dis)
			}

			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			bank := app.PRG[7]
			assert.True(t, bank.Offsets[0x200].IsType(program.FunctionReference))
			assert.Equal(t, !test.callback, bank.Offsets[0x202].IsType(program.FunctionReference))
			if test.callback {
				assert.Equal(t, []byte{0x4c, 0x80, 0xe3}, bank.Offsets[0x202].Data)
				assert.NotEmpty(t, bank.Offsets[0x202].Code)
			}
		})
	}
}

func indirectTableBoundaryCart(callback, knownBank bool) *cartridge.Cartridge {
	cart := newBankedCartridge(mmc2Mapper)
	boot := make([]byte, 0, 12)
	if knownBank {
		boot = append(boot, 0xa9, 0, 0x8d, 0, 0xa0)
	}

	if knownBank {
		boot = append(boot, 0x20, 0, 0x81, 0x20, 0, 0xe1, 0x40)
	} else {
		boot = append(boot, 0x20, 0, 0xe1, 0x20, 0, 0x81, 0x40)
	}

	copy(cart.PRG[0xe000:], boot)
	copy(cart.PRG[0xe100:], []byte{
		0xa6, 0x10, 0xbd, 0, 0xe2, 0x85, 0x40,
		0xbd, 1, 0xe2, 0x85, 0x41, 0x6c, 0x40, 0,
	})
	copy(cart.PRG[0xe200:], []byte{0x80, 0xe3, 0x4c, 0x80, 0xe3, 0, 0})
	cart.PRG[0xe380] = 0x60
	cart.PRG[0x4c] = 0x60
	if callback {
		copy(cart.PRG[0x100:], []byte{0xa9, 2, 0x85, 0x20, 0xa9, 0xe2, 0x85, 0x21, 0x6c, 0x20, 0})
	} else {
		cart.PRG[0x100] = 0x60
	}

	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}

func checkIndirectKnownSource(t *testing.T, dis *Disasm) {
	t.Helper()

	explorer, ok := dis.arch.(mappingExplorer)
	assert.True(t, ok)
	result, err := explorer.ExploreMappings(t.Context(), dis.mapper, mapper.ExplorationHints{})
	assert.NoError(t, err)
	known := false
	for _, view := range result.Views {
		if view.Bank == 7 && view.Origin == 0xe000 {
			known = slices.Contains(view.KnownCode, 0xe202)
		}
	}

	assert.True(t, known)
}
