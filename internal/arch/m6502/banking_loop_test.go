package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreCopiedBankPointer(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// Copy four ROM bytes to zero page. The last pair is an indirect jump
	// target whose function selects bank 2.
	copy(cart.PRG[0xe000:], []byte{
		0xa0, 0,
		0xb9, 0, 0xe2, 0x99, 0x10, 0, 0xc8, 0x98, 0xc9, 4, 0xd0, 0xf4,
		0x6c, 0x12, 0,
	})
	copy(cart.PRG[0xe200:], []byte{0, 0, 0, 0xe3})
	copy(cart.PRG[0xe300:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestCopyLoopFallback(t *testing.T) {
	for _, test := range []struct {
		name string
		body []byte
	}{
		{name: "unknown exit", body: []byte{0xa5, 0x60}},
		{name: "iteration limit", body: []byte{0xc8, 0xa9, 1}},
		{name: "unknown store address", body: []byte{0x95, 0x10, 0xc8, 0xc0, 4}},
		{name: "mapper write", body: []byte{0x8d, 0, 0xa0, 0xc8, 0xc0, 4}},
		{name: "I/O write", body: []byte{0x8d, 0, 0x20, 0xc8, 0xc0, 4}},
		{name: "another branch", body: []byte{0x90, 0, 0xc8, 0xc0, 4}},
		{name: "call", body: []byte{0x20, 0, 0xe1, 0xc8, 0xc0, 4}},
		{name: "jump", body: []byte{0x4c, 0, 0xe1}},
		{name: "unofficial", body: []byte{0x1a, 0xc8, 0xc0, 4}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ex, loc, next, branch := testCopyLoop(t, test.body)
			regs := registers{
				a:  fullyKnown(2),
				y:  fullyKnown(1),
				nz: fullyKnown(1),
			}
			assert.False(t, ex.followCopyLoop(loc, next, regs, branch))
			assert.Empty(t, ex.pending)
		})
	}
}

func TestCopyLoopExitAndByteWrap(t *testing.T) {
	for _, initial := range []byte{1, 0xfe} {
		ex, loc, next, branch := testCopyLoop(t, []byte{0xc8, 0xc0, 4})
		regs := registers{
			y:  fullyKnown(initial),
			nz: fullyKnown(1),
		}
		assert.True(t, ex.followCopyLoop(loc, next, regs, branch))
		assert.Len(t, ex.pending, 1)
		assert.Equal(t, next.pc, ex.pending[0].location.pc)
		assert.Equal(t, fullyKnown(4), ex.pending[0].registers.y)
		assert.Equal(t, fullyKnown(0), ex.pending[0].registers.nz)
		assert.Equal(t, fullyKnown(1), ex.pending[0].registers.carry)
	}
}

func TestCopyLoopRequiresKnownPath(t *testing.T) {
	ex, loc, next, branch := testCopyLoop(t, []byte{0xc8, 0xc0, 4})
	regs := registers{y: fullyKnown(1)}
	assert.False(t, ex.followCopyLoop(loc, next, regs, branch))
	regs.nz = fullyKnown(1)
	clear(ex.seen)
	assert.False(t, ex.followCopyLoop(loc, next, regs, branch))
	assert.Empty(t, ex.pending)
}

func TestCopyLoopKeepsInheritedReadDemand(t *testing.T) {
	ex, loc, next, branch := testCopyLoop(t, []byte{0xb9, 0, 0x80, 0x99, 0x10, 0, 0xc8, 0xc0, 4})
	reached := make([]flowLocation, 0, len(ex.seen))
	for at := range ex.seen {
		reached = append(reached, at)
	}
	clear(ex.seen)
	for _, at := range reached {
		at.state = ex.mem.Inherit(at.state, 0)
		ex.seen[at] = registers{}
	}
	loc.state = ex.mem.Inherit(loc.state, 0)
	next.state = loc.state
	regs := registers{
		y:  fullyKnown(1),
		nz: fullyKnown(1),
	}
	assert.False(t, ex.followCopyLoop(loc, next, regs, branch))
	assert.Empty(t, ex.pending)
}

func testCopyLoop(t *testing.T, body []byte) (*mappingExplorer, flowLocation, flowLocation, flowInstruction) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], body)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	loc := flowLocation{
		context: rootContext,
		state:   mem.Snapshot(),
		pc:      0xe000,
	}
	for loc.pc < 0xe000+uint16(len(body)) {
		ex.seen[loc] = registers{}
		ins, ok := readFlowInstruction(mem, loc.state, loc.pc)
		assert.True(t, ok)
		loc.pc += uint16(ins.size)
	}
	next := loc
	next.pc += 2
	branch := flowInstruction{
		op:      cpu6502.Opcodes[0xd0],
		operand: uint16(byte(-len(body) - 2)),
		size:    2,
	}
	return ex, loc, next, branch
}

func TestCopyLoopResolvesRAMInCaller(t *testing.T) {
	ex, loc, next, branch := testCopyLoop(t, []byte{0xb1, 0x10, 0x99, 0, 2, 0xc8, 0xc0, 4})
	reached := make([]flowLocation, 0, len(ex.seen))
	for at := range ex.seen {
		reached = append(reached, at)
	}
	clear(ex.seen)
	for _, at := range reached {
		at.context = 0
		ex.seen[at] = registers{}
	}
	loc.context = 0
	next.context = 0
	ex.summaries = []*callSummary{{entry: 0xe000}}
	ex.functions[0xe000] = []int{0}
	regs := registers{
		y:  fullyKnown(1),
		nz: fullyKnown(1),
	}
	regs.ram.sources = true
	regs.ram.write(0x10, fullyKnown(0))
	regs.ram.write(0x11, fullyKnown(0x60))
	assert.True(t, ex.followCopyLoop(loc, next, regs, branch))
	assert.Len(t, ex.pending, 1)
	assert.Equal(t, ramInputs{}, requestedRAMInputs(ex, 0xe000))
	assert.False(t, ex.summaries[0].obsolete)
	caller := registers{}
	for offset := uint16(1); offset < 4; offset++ {
		address, access := ex.mem.RAM(loc.state, 0x6000+offset)
		assert.Equal(t, mapper.RAMRead|mapper.RAMWrite, access)
		caller.ram.write(address, fullyKnown(byte(0x30+offset)))
	}
	returned := composeRegisters(caller, ex.pending[0].registers)
	for offset := uint16(1); offset < 4; offset++ {
		assert.Equal(t, fullyKnown(byte(0x30+offset)), returned.ram.read(0x200+offset))
	}
}

func TestCopiedRAMValuesKeepAllCallerTargets(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0xf0, 9, 0xad, 0x16, 0x40, 0xf0, 0x0c, 0x4c, 0, 0xe3})
	copy(cart.PRG[0xe00e:], []byte{0x4c, 0, 0xe1})
	copy(cart.PRG[0xe016:], []byte{0x4c, 0, 0xe2})
	for index := range 3 {
		target := uint16(0xe500 + index*0x110)
		entry := 0xe100 + index*0x100
		copy(cart.PRG[entry:], []byte{
			0xa9, 0, 0x85, 0x10, 0xa9, 0x60, 0x85, 0x11,
			0xa9, byte(target), 0x8d, 0, 0x60, 0xa9, byte(target >> 8), 0x8d, 1, 0x60,
			0x20, 0, 0xe4, 0x6c, 0, 2,
		})
		copy(cart.PRG[target:], []byte{0xa9, byte(index + 1), 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
		cart.PRG[(index+1)*0x2000] = 0x60
	}
	copy(cart.PRG[0xe400:], []byte{0xa0, 0, 0xb1, 0x10, 0x99, 0, 2, 0xc8, 0xc0, 2, 0xd0, 0xf6, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	for bank := 1; bank <= 3; bank++ {
		assert.True(t, markedEntry(mem, ex, lowerBank(bank*0x2000), 0x8000), "bank %d", bank)
	}
}

func TestCopiedRAMValueFeedsNestedBankArithmetic(t *testing.T) {
	for _, reload := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x85, 0x20, 0xa9, 0x60, 0x85, 0x21, 0xa9, 2, 0x8d, 0, 0x60, 0x20, 0, 0xe1, 0x4c, 0, 0x80})
		caller := []byte{0x20, 0, 0xe2}
		if reload {
			caller = append(caller, 0xa5, 0x10)
		}
		caller = append(caller, 0x29, 3, 0x8d, 0, 0xa0, 0x60)
		copy(cart.PRG[0xe100:], caller)
		copy(cart.PRG[0xe200:], []byte{0xa0, 0, 0xb1, 0x20, 0x85, 0x10, 0x60})
		cart.PRG[0x4000] = 0x60
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
	}
}
