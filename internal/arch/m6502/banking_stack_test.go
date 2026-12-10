package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestStackSavesRestoreEntryRegister(t *testing.T) {
	regs := registers{
		a: knownByte{
			from: entryA,
		},
	}
	for _, opcode := range []byte{0x48, 0x08, 0x28, 0xa9, 0x68} {
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 7,
		}
		regs = ins.apply(nil, mapper.Snapshot{}, regs)
	}
	assert.Equal(t, knownByte{
		from: entryA,
	}, regs.a)
	assert.Equal(t, stackConstants{}, regs.stack)
	caller := registers{
		a: fullyKnown(3),
	}
	assert.Equal(t, fullyKnown(3), composeRegisters(caller, regs).a)
}

func TestStackInvalidation(t *testing.T) {
	for _, test := range []struct {
		opcode  byte
		address uint16
		keep    bool
	}{
		{opcode: 0x8d, address: 0x100},
		{opcode: 0x8d, address: 0x9ff},
		{opcode: 0xee, address: 0x100},
		{opcode: 0x9d, address: 0x100},
		{opcode: 0x91, address: 0x10},
		{opcode: 0x9a},
		{opcode: 0x1a},
		{opcode: 0x8d, address: 0xff, keep: true},
		{opcode: 0x8d, address: 0x200, keep: true},
		{opcode: 0x8d, address: 0x2100, keep: true},
		{opcode: 0x4a, keep: true},
		{opcode: 0x6d, address: 0x100, keep: true},
		{opcode: 0xed, address: 0x100, keep: true},
		{opcode: 0x0d, address: 0x100, keep: true},
		{opcode: 0x4d, address: 0x100, keep: true},
		{opcode: 0x71, address: 0x10, keep: true},
		{opcode: 0x95, address: 0xf0, keep: true},
		{opcode: 0x96, address: 0xff, keep: true},
		{opcode: 0x9d, address: 0, keep: true},
		{opcode: 0x9d, address: 0x200, keep: true},
		{opcode: 0x99, address: 0x800, keep: true},
		{opcode: 0x9d, address: 0x801},
		{opcode: 0x99, address: 0x1f00, keep: true},
		{opcode: 0x9d, address: 0x2000, keep: true},
		{opcode: 0x9d, address: 0xff80, keep: true},
	} {
		regs := registers{
			a: fullyKnown(3),
		}
		regs.stack = regs.stack.push(regs.a)
		ins := flowInstruction{
			op:      cpu6502.Opcodes[test.opcode],
			operand: test.address,
		}
		next := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, test.keep, next.stack.peek().known(), "opcode %02x address %04x", test.opcode, test.address)
		assert.Equal(t, !test.keep, next.stack.unknown)
	}
}

func TestStackBoundsAndJoins(t *testing.T) {
	var stack stackConstants
	for i := range len(stack.values) + 1 {
		stack = stack.push(fullyKnown(byte(i)))
		assert.Equal(t, fullyKnown(byte(i)), stack.peek())
	}
	assert.True(t, stack.unknown)
	stack = stack.pop()
	assert.Equal(t, knownByte{}, stack.peek())
	stack = stack.pop()
	assert.True(t, stack.unknown)

	left := stackConstants{}
	right := stackConstants{}
	left = left.push(fullyKnown(0x30))
	right = right.push(fullyKnown(0x31))
	joined := left.join(right)
	assert.Equal(t, knownByte{
		value: 0x30,
		mask:  0xfe,
	}, joined.peek())
	assert.False(t, joined.unknown)
	assert.Equal(t, unknownStack(), left.join(stackConstants{}))
	right.unknown = true
	assert.True(t, left.join(right).unknown)
}

func TestStackWritesMatchEveryAbsoluteIndex(t *testing.T) {
	for base := range 1 << 16 {
		possible := false
		for index := range 256 {
			address := uint16(base + index)
			if address < 0x2000 && address&0x7ff >= 0x100 && address&0x7ff < 0x200 {
				possible = true
				break
			}
		}
		ins := flowInstruction{
			op:      cpu6502.Opcodes[0x9d],
			operand: uint16(base),
		}
		assert.Equal(t, possible, ins.mayWriteStack(registers{}), "base %04x", base)
	}
}

func TestStackAcrossCalls(t *testing.T) {
	caller := registers{}
	caller.stack = caller.stack.push(fullyKnown(3))
	callee, _ := inheritRegisters(caller, 0)
	assert.Equal(t, stackConstants{}, callee.stack)
	callee.stack = callee.stack.push(fullyKnown(7))
	callee.stack = callee.stack.pop()
	returned := composeRegisters(caller, callee)
	assert.Equal(t, caller.stack, returned.stack)
	callee.stack = callee.stack.pop()
	assert.Equal(t, unknownStack(), composeRegisters(caller, callee).stack)
}

func TestTailStackUsesCallerRegisters(t *testing.T) {
	caller := registers{
		a: fullyKnown(3),
		x: fullyKnown(4),
		y: fullyKnown(5),
	}
	stack := unknownStack().push(knownByte{
		from: entryA,
	}).push(knownByte{
		from: entryX,
	}).push(knownByte{
		from: entryY,
	})
	resolved := stack.resolve(caller)
	assert.Equal(t, fullyKnown(5), resolved.peek())
	resolved = resolved.pop()
	assert.Equal(t, fullyKnown(4), resolved.peek())
	resolved = resolved.pop()
	assert.Equal(t, fullyKnown(3), resolved.peek())
	assert.True(t, resolved.unknown)
	assert.Equal(t, knownByte{
		from: entryY,
	}, stack.peek())
}

func TestExploreStackSavedBankRegister(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 3, 0x20, 0, 0xe1, 0x4c, 0, 0xa0})
	// Save the bank number while A selects the mapper register.
	copy(cart.PRG[0xe100:], []byte{0x48, 0xa9, 7, 0x8d, 0, 0x80, 0x68, 0x8d, 1, 0x80, 0x60})
	cart.PRG[0x6000] = 0x60
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x4000
	}, 0xa000))
}

func TestExploreStackReturnTarget(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x4c, 0, 0xa0})
	// Push $E1FF. RTS continues at $E200, which selects bank 3 and returns.
	copy(cart.PRG[0xe100:], []byte{0xa9, 0xe1, 0x48, 0xa9, 0xff, 0x48, 0x60})
	copy(cart.PRG[0xe200:], []byte{0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x60})
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x4000
	}, 0xa000))
}

func TestExploreStackSavedAcrossWindowJump(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 3, 0x20, 0, 0xe1, 0x4c, 0, 0xa0})
	// The jump keeps the local bank save. It does not push a return address.
	copy(cart.PRG[0xe100:], []byte{0x48, 0xa9, 7, 0x8d, 0, 0x80, 0x4c, 0, 0xc1})
	copy(cart.PRG[0xc100:], []byte{0x68, 0x8d, 1, 0x80, 0x60})
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x4000
	}, 0xa000))
}

func TestStackBankSavesKeepCallerBanksSeparate(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 34,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0x4000:], []byte{0x20, 0, 0xf0, 0x60})
	copy(cart.PRG[0xd000:], []byte{0x20, 0, 0xf0, 0x60})
	for bank := range 2 {
		base := bank * 0x8000
		cart.PRG[base] = 0xff
		copy(cart.PRG[base+0x7000:], []byte{0xa9, byte(bank), 0x48, 0xa9, byte(bank ^ 1), 0x8d, 0, 0x80,
			0x4c, 0, 0xe0})
		copy(cart.PRG[base+0x6000:], []byte{0x68, 0x8d, 0, 0x80, 0x60})
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for bank := range byte(2) {
		state, handled := mem.Write(mem.PowerOn(), 0x8000, bank)
		assert.True(t, handled)
		ex.enqueue(flowLocation{
			context: rootContext,
			state:   state,
			pc:      0xc000 + uint16(bank)*0x1000,
		}, registers{})
	}
	assert.NoError(t, ex.explore(t.Context()))
	for bank := range 2 {
		for caller := range 2 {
			assert.Equal(t, bank == caller, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[4] == bank*0x8000
			}, 0xc003+uint16(caller)*0x1000), "bank %d caller %d", bank, caller)
		}
	}
}

func TestStackBankInputsRequireLiteralProducer(t *testing.T) {
	for _, test := range []struct {
		load  byte
		value byte
		want  uint8
	}{
		{load: 0xa9, value: 15, want: 1},
		{load: 0xa2, value: 15},
		{load: 0xa9, value: 14},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0x2000:], []byte{test.load, test.value, 0x48})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		caller, _ := mem.Write(mem.PowerOn(), 0xa000, 1)
		state := mem.Bind(mem.Inherit(caller, 0), caller, 1)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		ex.summaries = []*callSummary{{entry: 0x8000}}
		work := flowWork{
			location: flowLocation{
				context: 0,
				state:   state,
				pc:      0x8002,
			},
			registers: registers{
				a: fullyKnown(15),
			},
		}
		assert.Equal(t, test.want, ex.stackBankInputs(work, flowInstruction{
			op: cpu6502.Opcodes[0x48],
		}))
	}
}

func TestStackBankInputsUseLiteralOperandWindow(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0x3ffe:], []byte{0xa9, 15})
	cart.PRG[0xa000] = 0x48
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	caller, handled := mem.Write(mem.PowerOn(), 0xa000, 1)
	assert.True(t, handled)
	state := mem.Bind(mem.Inherit(caller, 0), caller, 1)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.summaries = []*callSummary{{entry: 0x9ffe}}
	work := flowWork{
		location: flowLocation{
			context: 0,
			state:   state,
			pc:      0xa000,
		},
		registers: registers{
			a: fullyKnown(15),
		},
	}
	assert.Equal(t, uint8(1), ex.stackBankInputs(work, flowInstruction{
		op: cpu6502.Opcodes[0x48],
	}))
}

func TestInlineReturnAcrossWindowJump(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0xff, 0xff, 0x4c, 0, 0xa0})
	copy(cart.PRG[0xe100:], []byte{
		0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
		0xa5, 0x16, 0x18, 0x69, 2, 0xa8,
		0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48, 0x4c, 0, 0xc1,
	})
	copy(cart.PRG[0xc100:], []byte{0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x60})
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}, 0xa000))
	for loc := range ex.seen {
		assert.False(t, loc.pc == 0xe003 || loc.pc == 0xe004)
	}
	for _, summary := range ex.summaries {
		if summary.entry == 0xc100 {
			assert.Equal(t, uint16(0xe005), summary.returnPC)
		}
	}
}

func TestStackReturnTarget(t *testing.T) {
	stack := unknownStack()
	_, known := stack.returnTarget()
	assert.False(t, known)
	stack = stack.push(fullyKnown(0xff))
	_, known = stack.returnTarget()
	assert.False(t, known)
	stack = stack.push(fullyKnown(0xff))
	target, known := stack.returnTarget()
	assert.True(t, known)
	assert.Equal(t, uint16(0), target)
	assert.Equal(t, uint8(2), stack.depth)
	stack.values[0] = knownByte{}
	_, known = stack.returnTarget()
	assert.False(t, known)
}
