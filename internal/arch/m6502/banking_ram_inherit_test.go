package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMKeepsEntryRegisterReferences(t *testing.T) {
	var ram ramConstants
	value := knownByte{
		from: entryX,
	}
	ram.write(0x10, value)
	assert.Equal(t, value, ram.read(0x10))
	joined := ram.join(ram)
	assert.Equal(t, value, joined.read(0x10))
	joined = ram.join(ramConstants{})
	assert.Equal(t, knownByte{}, joined.read(0x10))
	other := ram
	other.write(0x10, knownByte{
		from: entryY,
	})
	joined = ram.join(other)
	assert.Equal(t, knownByte{}, joined.read(0x10))
	ram.write(0x10, knownByte{})
	assert.Equal(t, knownByte{}, ram.read(0x10))
}

func TestIndirectIndexRequestsResolvablePointerInputs(t *testing.T) {
	for _, opcode := range []byte{0xb1, 0x91} {
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0xff,
		}
		regs := registers{
			y: knownByte{
				from: entryY,
			},
		}
		assert.Equal(t, cpuDependency(entryY), ins.indirectInputs(nil, mapper.Snapshot{}, regs).cpu)
		regs.ram.write(0xff, knownByte{})
		regs.ram.write(0, knownByte{})
		assert.Equal(t, dependency(0), ins.indirectInputs(nil, mapper.Snapshot{}, regs).cpu)
		regs.ram.write(0xff, fullyKnown(0x80))
		regs.ram.write(0, knownByte{
			from: entryX,
		})
		assert.Equal(t, cpuDependency(entryX)|cpuDependency(entryY), ins.indirectInputs(nil, mapper.Snapshot{}, regs).cpu)
		regs.ram.write(0, fullyKnown(0xe2))
		assert.Equal(t, cpuDependency(entryY), ins.indirectInputs(nil, mapper.Snapshot{}, regs).cpu)
		regs.ram = ramConstants{
			supplied: ramInputs{
				zero: [4]uint64{1, 0, 0, 1 << 63},
			},
		}
		assert.Equal(t, dependency(0), ins.indirectInputs(nil, mapper.Snapshot{}, regs).cpu)
	}
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0xa1],
		operand: 0x10,
	}
	assert.Equal(t, cpuDependency(entryX), ins.indirectInputs(nil, mapper.Snapshot{}, registers{
		x: knownByte{
			from: entryX,
		},
	}).cpu)
}

func TestReturnedRAMResolvesEntryRegisters(t *testing.T) {
	caller := registers{
		a: fullyKnown(0x12),
		x: knownByte{
			from: entryY,
		},
	}
	exit := registers{}
	exit.ram.write(0x10, knownByte{
		from: entryA,
	})
	exit.ram.write(0x11, knownByte{
		from: entryX,
	})
	exit.ram.write(0x12, knownByte{
		from: entryY,
	})
	returned := composeRegisters(caller, exit)
	assert.Equal(t, caller.a, returned.ram.read(0x10))
	assert.Equal(t, caller.x, returned.ram.read(0x11))
	assert.Equal(t, knownByte{}, returned.ram.read(0x12))
	outer := composeRegisters(registers{
		y: fullyKnown(0x34),
	}, returned)
	assert.Equal(t, fullyKnown(0x34), outer.ram.read(0x11))
}

func TestExplorePointerFromEntryRegisters(t *testing.T) {
	for _, readInHelper := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		// The helper builds a pointer from A and X. The ROM value selects
		// bank 2, whether the helper or the caller reads through the pointer.
		reset := []byte{0xa9, 0x80, 0xa2, 0xe2, 0x20, 0, 0xe1}
		helper := []byte{0x85, 0x10, 0x86, 0x11}
		read := []byte{0xa0, 0, 0xb1, 0x10}
		if readInHelper {
			helper = append(helper, read...)
		} else {
			reset = append(reset, read...)
		}
		reset = append(reset, 0x8d, 0, 0xa0, 0x4c, 0, 0x80)
		copy(cart.PRG[0xe000:], reset)
		copy(cart.PRG[0xe100:], append(helper, 0x60))
		cart.PRG[0xe280] = 2
		cart.PRG[0x4000] = 0x60
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
	}
}

func TestExploreIndirectEntryRegisterDependencies(t *testing.T) {
	for _, test := range []struct {
		name   string
		reset  []byte
		helper []byte
	}{
		{
			name:   "indexed indirect",
			reset:  []byte{0xa2, 1, 0xa0, 0xe2},
			helper: []byte{0xa9, 0x80, 0x85, 0, 0x84, 1, 0xa1, 0xff, 0x8d, 0, 0xa0, 0x60},
		},
		{
			name:   "indirect indexed",
			reset:  []byte{0xa2, 0xe2, 0xa0, 1},
			helper: []byte{0xa9, 0x7f, 0x85, 0xff, 0x86, 0, 0xb1, 0xff, 0x8d, 0, 0xa0, 0x60},
		},
		{
			name:   "jump page wrap",
			reset:  []byte{0xa9, 0x90, 0xa2, 0xe2},
			helper: []byte{0x85, 0xff, 0x86, 0, 0x6c, 0xff, 0x08},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], append(test.reset, 0x20, 0, 0xe1, 0x4c, 0, 0x80))
			copy(cart.PRG[0xe100:], test.helper)
			cart.PRG[0xe280] = 2
			copy(cart.PRG[0xe290:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x60})
			cart.PRG[0x4000] = 0x60
			cart.PRG[0x6000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
		})
	}
}
