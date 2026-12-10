package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreSplitDispatchWithUnknownDataBank(t *testing.T) {
	for _, index := range []byte{0, 4} {
		cart := splitBankCartridge(index)
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0), 0xe280))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0xe290))
		assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0xe290))
		assert.False(t, markedEntry(mem, ex, lowerBank(0x2000), 0xe280))
		returned := false
		for loc := range ex.seen {
			if loc.context == rootContext && loc.pc == 0xe005 {
				_, mapped := mem.ReadSnapshot(loc.state, 0x8000)
				assert.False(t, mapped)
				returned = true
			}
		}
		assert.True(t, returned)
		for _, view := range ex.results().Views {
			if view.Bank == 7 {
				assert.True(t, slices.Contains(view.Speculative, uint16(0xe280)))
				assert.True(t, slices.Contains(view.Speculative, uint16(0xe290)))
			}
		}
	}
}

func TestSplitDataBankKeepsDispatcherMapping(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	original, handled := mem.Write(mem.PowerOn(), 0xa000, 0)
	assert.True(t, handled)
	candidate, handled := mem.Write(original, 0xa000, 1)
	assert.True(t, handled)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for _, test := range []struct {
		pc   uint16
		same bool
	}{
		{
			pc:   0xe10a,
			same: true,
		},
		{
			pc: 0x800a,
		},
	} {
		loc := flowLocation{
			state: original,
			pc:    test.pc,
		}
		table := splitDispatch{
			start: test.pc - 10,
		}
		assert.Equal(t, test.same, ex.sameSplitInstructions(loc, table, candidate))
	}
	loc := flowLocation{
		state: original,
		pc:    0xe10a,
	}
	table := splitDispatch{
		start: 0xe100,
		table: splitJumpTable{
			low:  0x8000,
			high: 0x8010,
		},
	}
	assert.Equal(t, []mapper.Snapshot{original}, ex.splitDispatchStates(loc, table))
}

func TestSplitDataBankResolvesUnknownTargetBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0x4010] = 0xa1
	cart.PRG[0x6100] = 0x60
	copy(cart.PRG[0xe000:], []byte{0xa9, 6, 0x8d, 0, 0x80, 0xa2, 0, 0x20, 0, 0xe1, 0x60})
	copy(cart.PRG[0xe100:], []byte{
		0xbd, 0, 0x80, 0x85, 0x40,
		0xbd, 0x10, 0x80, 0x85, 0x41,
		0x6c, 0x40, 0,
	})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	targetBank := func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}
	assert.True(t, markedEntry(mem, ex, targetBank, 0xa100))
}

func TestGuessedDispatcherDoesNotGuessDataBanks(t *testing.T) {
	cart := splitBankCartridge(0)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.enqueue(flowLocation{
		context:     rootContext,
		state:       mem.PowerOn(),
		pc:          0xe000,
		speculative: true,
	}, registers{})
	assert.NoError(t, ex.explore(t.Context()))
	anyMapping := func(mapper.Mapping) bool {
		return true
	}
	assert.False(t, markedEntry(mem, ex, anyMapping, 0xe280))
	assert.False(t, markedEntry(mem, ex, anyMapping, 0xe290))
}

func splitBankCartridge(index byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[int(index)] = 0x80
	cart.PRG[0x10+int(index)] = 0xe2
	cart.PRG[0x2000+int(index)] = 0x90
	cart.PRG[0x2010+int(index)] = 0xe2
	copy(cart.PRG[0xe000:], []byte{0xa2, index, 0x20, 0, 0xe1, 0x60})
	copy(cart.PRG[0xe100:], []byte{
		0xbd, 0, 0x80, 0x85, 0x40,
		0xbd, 0x10, 0x80, 0x85, 0x41,
		0x6c, 0x40, 0,
	})
	cart.PRG[0xe280] = 0x60
	cart.PRG[0xe290] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
