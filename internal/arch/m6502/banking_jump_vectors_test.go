package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestAdjacentJumpVectorsKeepPointerBits(t *testing.T) {
	for _, pointer := range []uint16{0x13, 0xff} {
		for _, lowKnown := range []bool{false, true} {
			t.Run(fmt.Sprintf("%04X/%t", pointer, lowKnown), func(t *testing.T) {
				mem, ex := exploreTestCart(t, adjacentJumpVectorCart(pointer, lowKnown), mapper.ExplorationHints{})
				assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
				assert.Equal(t, !lowKnown, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
				assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
			})
		}
	}
}

func TestAdjacentJumpVectorsRequireRepeatedStubs(t *testing.T) {
	cart := adjacentJumpVectorCart(0x13, false)
	cart.PRG[0xe106] = 0x60
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestAdjacentJumpVectorsRejectDifferentPointerBits(t *testing.T) {
	cart := adjacentJumpVectorCart(0x13, true)
	cart.PRG[0xe001] = 7
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestGuessedCodeDoesNotInferAdjacentJumpVectors(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, adjacentJumpVectorCart(0x13, false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.enqueue(flowLocation{
		context:     rootContext,
		state:       mem.PowerOn(),
		pc:          0xe000,
		speculative: true,
	}, registers{})
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func adjacentJumpVectorCart(pointer uint16, lowKnown bool) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	address := pointer&0xff00 | uint16(byte(pointer+1))
	value := byte(0xe1)
	if lowKnown {
		address = pointer
		value = 3
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, value, 0x8d, byte(address), byte(address >> 8), 0x20, 0, 0xe1, 0x60})
	copy(cart.PRG[0xe100:], []byte{0x6c, byte(pointer), byte(pointer >> 8), 0x4c, 0, 0xe2, 0x4c, 0x10, 0xe2})
	for index := range 2 {
		copy(cart.PRG[0xe200+index*16:], []byte{0xa9, byte(index + 2), 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
		cart.PRG[(index+2)*0x2000] = 0x60
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}
