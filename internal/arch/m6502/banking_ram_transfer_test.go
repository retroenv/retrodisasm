package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMJumpFollowsCopiedBankSwitch(t *testing.T) {
	for _, entry := range []uint16{0x300, 0xb00, 0x6010} {
		cart := ramJumpCartridge(entry, []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 0, 0x90})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
	}
}

func TestRAMJumpKeepsCallerRegisterValues(t *testing.T) {
	cart := ramJumpCartridge(0x300, []byte{0x8e, 0, 0xa0, 0x4c, 0, 0x90})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
}

func TestRAMJumpRequestsCallerCodeAndRegisters(t *testing.T) {
	cart := ramJumpCartridge(0x300, []byte{0x8e, 0, 0xa0, 0x4c, 0, 0x90})
	entry := 6*5 + 2
	copy(cart.PRG[0xe000+entry:], []byte{0x20, 0, 0xe2, 0x60})
	copy(cart.PRG[0xe200:], []byte{0x4c, 0, 3})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
}

func TestRAMJumpRejectsIncompleteOrChangedCode(t *testing.T) {
	for _, code := range [][]byte{
		{0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 0},
		{0xa9, 1, 0x8d, 0, 0xa0, 0x8d, 0x0a, 3, 0x4c, 0, 0x90},
	} {
		cart := ramJumpCartridge(0x300, code)
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.False(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	}
}

func TestRAMJumpFollowsBranchAndCall(t *testing.T) {
	for _, code := range [][]byte{
		{0xa9, 1, 0x8d, 0, 0xa0, 0x20, 0, 0x90},
		{0xa9, 1, 0x8d, 0, 0xa0, 0xd0, 0, 0x4c, 0, 0x90},
	} {
		cart := ramJumpCartridge(0x300, code)
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	}
}

func ramJumpCartridge(entry uint16, code []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	setup := make([]byte, 0, 5*len(code)+5)
	for i, value := range code {
		address := entry + uint16(i)
		setup = append(setup, 0xa9, value, 0x8d, byte(address), byte(address>>8))
	}

	setup = append(setup, 0xa2, 1, 0x4c, byte(entry), byte(entry>>8))
	copy(cart.PRG[0xe000:], setup)
	copy(cart.PRG[0x3000:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
