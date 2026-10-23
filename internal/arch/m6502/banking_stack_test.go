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
		a: knownByte{from: entryA},
	}
	for _, opcode := range []byte{0x48, 0x08, 0x28, 0xa9, 0x68} {
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 7,
		}
		regs = ins.apply(nil, mapper.Snapshot{}, regs)
	}
	assert.Equal(t, knownByte{from: entryA}, regs.a)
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

	left, right := stackConstants{}, stackConstants{}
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
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool { return key[5] == 0x6000 }, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool { return key[5] == 0x4000 }, 0xa000))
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
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool { return key[5] == 0x6000 }, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool { return key[5] == 0x4000 }, 0xa000))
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
