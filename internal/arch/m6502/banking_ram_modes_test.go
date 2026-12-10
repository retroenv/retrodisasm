package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestObservedRAMModeReplaysRoot(t *testing.T) {
	for _, rootFirst := range []bool{false, true} {
		mem, ex := ramModeTestExplorer(t)
		roots := []mapper.Entry{{State: mem.PowerOn(), Address: 0xe100}}
		if rootFirst {
			ex.seedEntries(roots)
			ex.seedVectors(mem.PowerOn(), cpu6502.ResetAddress)
		} else {
			ex.seedVectors(mem.PowerOn(), cpu6502.ResetAddress)
			ex.seedEntries(roots)
		}
		assert.NoError(t, ex.explore(t.Context()))
		assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == 0x6000
		}, 0xa000))
	}
}

func TestGuessedRAMModeDoesNotReplayRoot(t *testing.T) {
	mem, ex := ramModeTestExplorer(t)
	ex.seedEntries([]mapper.Entry{
		{State: mem.PowerOn(), Address: 0xe000, Speculative: true},
		{State: mem.PowerOn(), Address: 0xe100},
	})
	assert.NoError(t, ex.explore(t.Context()))
	assert.Empty(t, ex.ramModes)
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}, 0xa000))
}

func TestRAMModeReplayKeepsDisabledAndProtectedRoots(t *testing.T) {
	for _, value := range []byte{0, 0xc0} {
		mem, ex := ramModeTestExplorer(t)
		state, handled := mem.Write(mem.PowerOn(), 0xa001, value)
		assert.True(t, handled)
		ex.seedVectors(mem.PowerOn(), cpu6502.ResetAddress)
		ex.seedEntries([]mapper.Entry{{State: state, Address: 0xe100}})
		assert.NoError(t, ex.explore(t.Context()))
		assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == 0x6000
		}, 0xa000))
	}
}

func ramModeTestExplorer(t *testing.T) (*mapper.Mapper, *mappingExplorer) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 7, 0x8d, 0, 0x80, 0xa9, 0x80, 0x8d, 1, 0xa0, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 0, 0x8d, 0x38, 0x60, 0xa9, 0xe2, 0x8d, 0x39, 0x60, 0x6c, 0x38, 0x60})
	copy(cart.PRG[0xe200:], []byte{0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x4c, 0, 0xa0})
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	return mem, newMappingExplorer(mem, mapper.ExplorationHints{}, false)
}
