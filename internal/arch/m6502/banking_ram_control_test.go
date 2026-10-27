package m6502

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMProgramBranchesAndROMCalls(t *testing.T) {
	for _, selector := range []byte{1, 8} {
		t.Run(strconv.Itoa(int(selector)), func(t *testing.T) {
			cart := ramControlCartridge(selector)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			bank := 1
			if selector == 8 {
				bank = 3
			}

			assert.True(t, markedEntry(mem, ex, lowerBank(bank*0x2000), 0x9000))
			assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
			if selector == 8 {
				assert.True(t, ramControlHelperReached(ex))
			}
		})
	}
}

func TestRAMProgramFollowsUnknownBranch(t *testing.T) {
	cart := ramControlCartridge(0)
	copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0x85, 0x10})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x9000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
}

func TestRAMProgramStopsWhenHelperChangesCode(t *testing.T) {
	cart := ramControlCartridge(8)
	copy(cart.PRG[0xe300:], []byte{0xa9, 0, 0x8d, 0x10, 3, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, ramControlHelperReached(ex))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x9000))
}

func TestRAMProgramJoinsLoopValues(t *testing.T) {
	cart := ramJumpCartridge(0x300, []byte{
		0xa2, 0x10, 0xca, 0xd0, 0xfd,
		0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 0, 0x90,
	})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	assert.False(t, ex.limited)
	assert.True(t, len(ex.ramSeen) < 64)
}

func TestRAMProgramKeepsConsecutiveBranchFlags(t *testing.T) {
	cart := ramJumpCartridge(0x300, []byte{
		0xad, 0x16, 0x40, 0xd0, 12, 0xd0, 5,
		0xa9, 1, 0x4c, 0x16, 3,
		0xa9, 0, 0x4c, 0x16, 3,
		0xa9, 3, 0x4c, 0x16, 3,
		0x8d, 0, 0xa0, 0x4c, 0, 0x90,
	})
	copy(cart.PRG[0x7000:], []byte{0xa9, 0x43, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x9000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x9000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x9000))
}

func TestRAMProgramControlReadForgetsBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 111,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0x8000:], []byte{0xa9, 0x43, 0x60})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	state, handled := mem.Write(mem.PowerOn(), 0x5000, 0)
	assert.True(t, handled)
	regs := registers{}
	for i, value := range []byte{0xad, 0, 0x50, 0x4c, 0, 0x80} {
		regs.ram.write(uint16(0x300+i), fullyKnown(value))
	}
	loc := flowLocation{
		context: rootContext,
		state:   state,
		pc:      0x9000,
	}
	assert.True(t, ex.followRAMJump(loc, 0x300, regs))
	assert.NoError(t, ex.explore(t.Context()))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x8000), 0x8000))
}

func ramControlCartridge(selector byte) *cartridge.Cartridge {
	cart := ramJumpCartridge(0x300, []byte{
		0xa5, 0x10, 0xc9, 8, 0xd0, 10,
		0xa9, 2, 0x8d, 0, 0xa0, 0x20, 0, 0xe3,
		0xa5, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x90,
	})
	setup := append([]byte{0xa9, selector, 0x85, 0x10, 0xea}, cart.PRG[0xe000:0xe080]...)
	copy(cart.PRG[0xe000:], setup)
	copy(cart.PRG[0xe300:], []byte{0xa9, 3, 0x85, 0x10, 0xa2, 2, 0x60})
	copy(cart.PRG[0x7000:], []byte{0xa9, 0x43, 0x60})

	return cart
}

func ramControlHelperReached(ex *mappingExplorer) bool {
	for loc := range ex.seen {
		if loc.pc == 0xe300 {
			return true
		}
	}

	return false
}
