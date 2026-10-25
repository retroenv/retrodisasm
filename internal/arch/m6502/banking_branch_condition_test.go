package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestBranchFactChecksTheCurrentOpcode(t *testing.T) {
	cart := counterLoopCartridge([]byte{0x60})
	copy(cart.PRG[0xe005:], []byte{0xf0, 0, 0x60})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	loc := flowLocation{
		state: ex.mem.PowerOn(),
	}
	condition := ex.successorCondition(loc, 0xe005, cpu6502.BneName, false)
	for _, test := range []struct {
		name   string
		opcode byte
		carry  knownByte
		taken  bool
		known  bool
	}{
		{name: "same flag", opcode: 0xf0, taken: true, known: true},
		{name: "opposite flag test", opcode: 0xd0, known: true},
		{name: "unknown carry", opcode: 0x90},
		{name: "unknown overflow", opcode: 0x70},
		{name: "known carry", opcode: 0x90, carry: fullyKnown(1), known: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ins := flowInstruction{op: cpu6502.Opcodes[test.opcode]}
			regs := registers{
				condition: condition,
				carry:     test.carry,
			}
			taken, known := ins.branchOutcome(regs)
			assert.Equal(t, test.taken, taken)
			assert.Equal(t, test.known, known)
		})
	}
}

func TestExploreAdjacentBranchConditions(t *testing.T) {
	for _, test := range []struct {
		name         string
		first        byte
		second       byte
		independent  bool
		fallsThrough bool
		secondTaken  bool
	}{
		{name: "BNE BEQ", first: 0xd0, second: 0xf0, secondTaken: true},
		{name: "BEQ BNE", first: 0xf0, second: 0xd0, secondTaken: true},
		{name: "BCC BCS", first: 0x90, second: 0xb0, secondTaken: true},
		{name: "BCS BCC", first: 0xb0, second: 0x90, secondTaken: true},
		{name: "BPL BMI", first: 0x10, second: 0x30, secondTaken: true},
		{name: "BMI BPL", first: 0x30, second: 0x10, secondTaken: true},
		{name: "BVC BVS", first: 0x50, second: 0x70, secondTaken: true},
		{name: "BVS BVC", first: 0x70, second: 0x50, secondTaken: true},
		{name: "same condition", first: 0xd0, second: 0xd0, fallsThrough: true},
		{name: "different flags", first: 0xd0, second: 0xb0, fallsThrough: true, secondTaken: true},
		{
			name:         "independent second branch entry",
			first:        0xd0,
			second:       0xf0,
			independent:  true,
			fallsThrough: true,
			secondTaken:  true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := counterLoopCartridge([]byte{0x60})
			copy(cart.PRG[0xe000:], []byte{
				0xad, 0x16, 0x40, test.first, 0x0b, test.second, 0x19,
				0x20, 0, 0xe3, 0x60,
			})
			cart.PRG[0xe010] = 0x60
			cart.PRG[0xe020] = 0x60
			if test.independent {
				copy(cart.PRG[0xfffa:], []byte{5, 0xe0})
			}

			_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			visited := set.New[uint16]()
			for loc := range ex.seen {
				visited.Add(loc.pc)
			}

			assert.True(t, visited.Contains(0xe010))
			assert.Equal(t, test.secondTaken, visited.Contains(0xe020))
			assert.Equal(t, test.fallsThrough, visited.Contains(0xe300))
		})
	}
}

func TestExploreBranchTargetKeepsTestedCondition(t *testing.T) {
	for _, test := range []struct {
		name         string
		second       byte
		fallsThrough bool
		secondTaken  bool
	}{
		{name: "same flag and condition", second: 0xd0, secondTaken: true},
		{name: "opposite condition", second: 0xf0, fallsThrough: true},
		{name: "different flag", second: 0xb0, fallsThrough: true, secondTaken: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := counterLoopCartridge([]byte{0x60})
			copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0xd0, 0x0b, 0x60})
			copy(cart.PRG[0xe010:], []byte{test.second, 0x0e, 0x20, 0, 0xe3, 0x60})
			cart.PRG[0xe020] = 0x60
			_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			visited := set.New[uint16]()
			for loc := range ex.seen {
				visited.Add(loc.pc)
			}

			assert.Equal(t, test.secondTaken, visited.Contains(0xe020))
			assert.Equal(t, test.fallsThrough, visited.Contains(0xe300))
		})
	}
}

func TestExploreInstructionClearsBranchCondition(t *testing.T) {
	cart := counterLoopCartridge([]byte{0x60})
	copy(cart.PRG[0xe000:], []byte{
		0xad, 0x16, 0x40, 0xd0, 0x0b, 0xa9, 0, 0xd0, 0x17,
		0x20, 0, 0xe3, 0x60,
	})
	cart.PRG[0xe010] = 0x60
	cart.PRG[0xe020] = 0x60
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	visited := set.New[uint16]()
	for loc := range ex.seen {
		visited.Add(loc.pc)
	}

	assert.True(t, visited.Contains(0xe010))
	assert.False(t, visited.Contains(0xe020))
	assert.True(t, visited.Contains(0xe300))
}

func TestExploreGuessedBranchKeepsUncertainAlignment(t *testing.T) {
	cart := counterLoopCartridge([]byte{0x60})
	copy(cart.PRG[0xe000:], []byte{
		0xad, 0x16, 0x40, 0xd0, 0x0b, 0xf0, 0x19,
		0x20, 0, 0xe3, 0x60,
	})
	cart.PRG[0xe010] = 0x60
	cart.PRG[0xe020] = 0x60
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
	visited := set.New[uint16]()
	for loc := range ex.seen {
		visited.Add(loc.pc)
	}

	assert.True(t, visited.Contains(0xe300))
}
