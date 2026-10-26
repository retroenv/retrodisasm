package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestKnownIndirectIndexedAddresses(t *testing.T) {
	for _, opcode := range []byte{0xa1, 0x81, 0xb1, 0x91} {
		regs := registers{
			x: fullyKnown(1),
			y: fullyKnown(2),
		}
		regs.ram.write(0xff, fullyKnown(0xff))
		regs.ram.write(0, fullyKnown(0xff))
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0xff,
		}
		want := uint16(1)
		if opcode == 0xa1 || opcode == 0x81 {
			ins.operand = 0xfe
			want = 0xffff
		}
		address, known := ins.address(regs)
		assert.True(t, known)
		assert.Equal(t, want, address)
		regs.ram.write(0, knownByte{})
		_, known = ins.address(regs)
		assert.False(t, known)
		regs.ram.write(0, fullyKnown(0xff))
		regs.x = knownByte{}
		regs.y = knownByte{}
		_, known = ins.address(regs)
		assert.False(t, known)
	}
}

func TestIndirectXPointerIndexWrap(t *testing.T) {
	regs := registers{
		x: fullyKnown(1),
	}
	regs.ram.write(0, fullyKnown(0x34))
	regs.ram.write(1, fullyKnown(0x92))
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0xa1],
		operand: 0xff,
	}
	address, known := ins.address(regs)
	assert.True(t, known)
	assert.Equal(t, uint16(0x9234), address)
}

func TestReturnedRAMKeepsUnchangedCallerConstants(t *testing.T) {
	caller := registers{}
	exit := registers{}
	caller.ram.write(0x10, fullyKnown(1))
	caller.ram.write(0x11, fullyKnown(2))
	exit.ram.write(0x10, fullyKnown(3))
	returned := composeRegisters(caller, exit)
	assert.Equal(t, fullyKnown(3), returned.ram.read(0x10))
	assert.Equal(t, fullyKnown(2), returned.ram.read(0x11))
	assert.Equal(t, caller, composeRegisters(caller, caller))
}

func TestIndirectStoreKeepsUnchangedConstants(t *testing.T) {
	regs := registers{
		a: fullyKnown(0x42),
		y: fullyKnown(1),
	}
	regs.ram.write(0x10, fullyKnown(0x1f))
	regs.ram.write(0x11, fullyKnown(0))
	regs.ram.write(0x30, fullyKnown(0x55))
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x91],
		operand: 0x10,
	}
	next := ins.apply(nil, mapper.Snapshot{}, regs)
	assert.Equal(t, fullyKnown(0x42), next.ram.read(0x20))
	assert.Equal(t, fullyKnown(0x55), next.ram.read(0x30))
	regs.ram.write(0x11, knownByte{})
	next = ins.apply(nil, mapper.Snapshot{}, regs)
	assert.Equal(t, knownByte{
		value: 2,
		mask:  0xa2,
	}, next.ram.read(0x10))
	assert.Equal(t, knownByte{
		value: 0x40,
		mask:  0xe8,
	}, next.ram.read(0x30))
	assert.Equal(t, allRAMInputs, next.ram.written)
}

func TestExploreReturnedRAMBankPointer(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// The helper returns a ROM pointer. Its caller reads the bank number
	// through that pointer and selects only bank 2.
	copy(cart.PRG[0xe000:], []byte{
		0x20, 0, 0xe1, 0xa0, 1, 0xb1, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
	})
	copy(cart.PRG[0xe100:], []byte{0xa9, 0, 0x85, 0x10, 0xa9, 0xe2, 0x85, 0x11, 0x60})
	cart.PRG[0xe201] = 2
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestExploreIndirectReadInInheritedBank(t *testing.T) {
	for _, opcode := range []byte{0xa1, 0xb1} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		// The caller selects bank 2. The helper reads a value from that
		// inherited bank through a pointer, then returns bank number 3.
		copy(cart.PRG[0xe000:], []byte{
			0xa9, 2, 0x8d, 0, 0xa0, 0x20, 0, 0xe1, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
		})
		copy(cart.PRG[0xe100:], []byte{
			0xa9, 0x80, 0x85, 0x10, 0x85, 0x11, 0xa2, 0, 0xa0, 0, opcode, 0x10, 0x60,
		})
		cart.PRG[0x4080] = 3
		cart.PRG[0x4000] = 0x60
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	}
}
