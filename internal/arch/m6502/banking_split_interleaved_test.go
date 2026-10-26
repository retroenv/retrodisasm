package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreInterleavedDispatchTargets(t *testing.T) {
	for _, selected := range []bool{false, true} {
		cart := interleavedDispatchCartridge(selected)
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		anyMapping := func(mapper.Mapping) bool { return true }
		assert.Equal(t, !selected, markedEntry(mem, ex, anyMapping, 0xe280))
		assert.Equal(t, !selected, markedEntry(mem, ex, anyMapping, 0xe290))
		assert.True(t, markedEntry(mem, ex, anyMapping, 0xe2a0))
		assert.True(t, markedEntry(mem, ex, anyMapping, 0xe2b0))
		assert.False(t, markedEntry(mem, ex, anyMapping, 0xe2c0))
	}
}

func TestInterleavedDispatchRequiresAlignedIndex(t *testing.T) {
	cart := interleavedDispatchCartridge(false)
	copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0xaa, 0x20, 0, 0xe1, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	anyMapping := func(mapper.Mapping) bool { return true }
	for _, target := range []uint16{0xe280, 0xe290, 0xe2a0, 0xe2b0} {
		assert.False(t, markedEntry(mem, ex, anyMapping, target))
	}
}

func TestInterleavedDispatchStopsAtTargetCode(t *testing.T) {
	cart := interleavedDispatchCartridge(false)
	copy(cart.PRG, []byte{4, 0x80, 0x80, 0xe2, 0x4c, 0x80, 0xe2})
	cart.PRG[0x4c] = 0x60
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0), 0x8004))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x804c))
}

func TestGuessedDispatcherDoesNotInferWordTargets(t *testing.T) {
	cart := interleavedDispatchCartridge(true)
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
	anyMapping := func(mapper.Mapping) bool { return true }
	assert.False(t, markedEntry(mem, ex, anyMapping, 0xe2a0))
	assert.False(t, markedEntry(mem, ex, anyMapping, 0xe2b0))
}

func interleavedDispatchCartridge(selected bool) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0x80, 0xe2, 0x90, 0xe2, 0, 0, 0xc0, 0xe2})
	copy(cart.PRG[0x2000:], []byte{0xa0, 0xe2, 0xb0, 0xe2, 0, 0, 0xc0, 0xe2})
	var reset []byte
	if selected {
		reset = append(reset, 0xa9, 1, 0x8d, 0, 0xa0)
	}
	reset = append(reset, 0xad, 0x16, 0x40, 0x0a, 0xaa, 0x20, 0, 0xe1, 0x60)
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[0xe100:], []byte{
		0xbd, 0, 0x80, 0x85, 0x40,
		0xbd, 1, 0x80, 0x85, 0x41,
		0x6c, 0x40, 0,
	})
	for _, target := range []int{0xe280, 0xe290, 0xe2a0, 0xe2b0, 0xe2c0} {
		cart.PRG[target] = 0x60
	}

	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
