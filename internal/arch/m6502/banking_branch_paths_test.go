package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestExploreLoopPointerIndices(t *testing.T) {
	for _, index := range []string{"X", "Y"} {
		t.Run(index, func(t *testing.T) {
			cart := loopExitCart(false)
			cart.PRG[0xe00d] = 0xe5
			if index == "X" {
				copy(cart.PRG[0xe100:], []byte{
					0xa2, 0,
					0xad, 0x40, 6, 0x0a, 0xb0, 8,
					0xe8, 0xe8, 0x8a, 0xc9, 4, 0xd0, 0xf3, 0x60,
					0xbd, 0, 0xe2, 0x85, 0x12, 0xe8,
					0xbd, 0, 0xe2, 0x85, 0x13, 0x60,
				})
			}
			copy(cart.PRG[0xe500:], []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
			cart.PRG[0x2000] = 0x60
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			for _, bank := range []int{0x2000, 0x4000, 0x6000} {
				assert.True(t, markedEntry(mem, ex, lowerBank(bank), 0x8000))
			}
		})
	}
}

func TestExploreLoopPointerCallOrigins(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x12, 0xa9, 0xe5, 0x85, 0x13,
		0xa2, 0, 0x20, 0, 0xe1, 0x20, 0x80, 0xe1, 0x6c, 0x12, 0,
	})
	// The default target calls the same helper with a different table index.
	// Both helper analyses return to the same instruction in the caller.
	copy(cart.PRG[0xe100:], []byte{
		0x86, 0x10, 0xa9, 0xe2, 0x85, 0x11, 0xa0, 0,
		0xad, 0x40, 6, 0x0a, 0xb0, 8,
		0xc8, 0xc8, 0x98, 0xc9, 4, 0xd0, 0xf3, 0x60,
		0xb1, 0x10, 0x85, 0x12, 0xc8, 0xb1, 0x10, 0x85, 0x13, 0x60,
	})
	cart.PRG[0xe180] = 0x60
	copy(cart.PRG[0xe200:], []byte{0, 0xe3, 0, 0xe4})
	copy(cart.PRG[0xe220:], []byte{0, 0xe6, 0, 0xe7})
	copy(cart.PRG[0xe300:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xe500:], []byte{0xa2, 0x20, 0x4c, 0x0a, 0xe0})
	copy(cart.PRG[0xe600:], []byte{0xa9, 3, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0xe400] = 0x60
	cart.PRG[0xe700] = 0x60
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestLoopPathIndexBudget(t *testing.T) {
	paths := loopPaths{}
	assert.Equal(t, uint16(0), paths.indexKey(knownByte{}))
	keys := set.New[uint16]()
	for value := range byte(loopIndexLimit) {
		index := fullyKnown(value * 17)
		key := paths.indexKey(index)
		assert.NotEqual(t, uint16(0), key)
		assert.False(t, keys.Contains(key))
		keys.Add(key)
		assert.Equal(t, key, paths.indexKey(index))
	}
	for value := range 256 {
		index := fullyKnown(byte(value))
		key := paths.indexKey(index)
		if value%17 == 0 {
			assert.True(t, keys.Contains(key))
		} else {
			assert.Equal(t, uint16(0), key)
		}
	}
	assert.Equal(t, uint16(0), paths.indexKey(knownByte{
		value: 0xf0,
		mask:  0xf0,
	}))
}

func TestLoopPathOriginsAndRetirement(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, loopExitCart(false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.summaries = []*callSummary{{}, {}}
	loc := flowLocation{
		context: 0,
		state:   mem.PowerOn(),
		pc:      0xe106,
	}
	next := loc
	next.pc += 2
	branch, ok := readFlowInstruction(mem, loc.state, loc.pc)
	assert.True(t, ok)
	regs := registers{y: fullyKnown(0)}
	first := ex.loopBranchPath(loc, next, regs, branch)
	assert.NotEqual(t, branchPath(0), first)
	assert.Equal(t, first, ex.loopBranchPath(loc, next, regs, branch))
	assert.NotEqual(t, first, first|1)
	loc.context = 1
	second := ex.loopBranchPath(loc, next, regs, branch)
	assert.NotEqual(t, first, second)
	loc.speculative = true
	guessed := ex.loopBranchPath(loc, next, regs, branch)
	assert.NotEqual(t, second, guessed)
	ex.summaries[0].obsolete = true
	ex.retireCaches()
	assert.Len(t, ex.loopPaths, 2)
	loc.speculative = false
	assert.Equal(t, second, ex.loopBranchPath(loc, next, regs, branch))
	ex.summaries = append(ex.summaries, &callSummary{})
	loc.context = 2
	third := ex.loopBranchPath(loc, next, regs, branch)
	assert.NotEqual(t, first, third)
	assert.NotEqual(t, second, third)
	assert.NotEqual(t, guessed, third)
}

func TestLoopPathPhysicalOrigins(t *testing.T) {
	cart := loopExitCart(false)
	for _, physical := range []int{0x106, 0x4106} {
		copy(cart.PRG[physical:], cart.PRG[0xe106:0xe11a])
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	state, _ := mem.Write(mem.PowerOn(), 0xa000, 0)
	loc := flowLocation{
		context: rootContext,
		state:   state,
		pc:      0x8106,
	}
	next := loc
	next.pc += 2
	branch, ok := readFlowInstruction(mem, loc.state, loc.pc)
	assert.True(t, ok)
	regs := registers{y: fullyKnown(0)}
	first := ex.loopBranchPath(loc, next, regs, branch)
	loc.state, _ = mem.Write(loc.state, 0xa000, 2)
	second := ex.loopBranchPath(loc, next, regs, branch)
	assert.NotEqual(t, first, second)
}

func TestLoopPathIDExhaustionKeepsSharedPaths(t *testing.T) {
	for _, last := range []branchPath{^branchPath(0), ^branchPath(0) - loopPathSpan} {
		mem, err := mapper.New(&Arch6502{}, loopExitCart(false))
		assert.NoError(t, err)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		ex.nextLoopPath = last
		loc := flowLocation{
			context: rootContext,
			state:   mem.PowerOn(),
			pc:      0xe106,
		}
		next := loc
		next.pc += 2
		branch, ok := readFlowInstruction(mem, loc.state, loc.pc)
		assert.True(t, ok)
		path := ex.loopBranchPath(loc, next, registers{y: fullyKnown(255)}, branch)
		assert.Equal(t, unknownLoopPath, path)
		assert.NotEqual(t, path, path|1)
		assert.Equal(t, last, ex.nextLoopPath)
		assert.Empty(t, ex.loopPaths)
	}
}
