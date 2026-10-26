package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestUncertainStoreKeepsCommonRAMBits(t *testing.T) {
	for _, opcode := range []byte{0x95, 0x94, 0x96, 0x9d, 0x99, 0x91, 0x81} {
		regs := uncertainStoreRegisters(opcode)
		regs.ram.values.write(0x93, fullyKnown(0x55))
		regs.ram.sources = true
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0x80,
		}
		result := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, knownByte{
			value: 0x55,
			mask:  0xfd,
		}, result.ram.read(0x93), "opcode %02X", opcode)
		assert.True(t, result.ram.written.contains(0x93))
		assert.True(t, result.ram.sources)
		assert.Equal(t, fullyKnown(0x55), regs.ram.read(0x93))
	}
}

func TestUncertainStoreKeepsCartridgeRAMBits(t *testing.T) {
	for _, opcode := range []byte{0x9d, 0x99, 0x91, 0x81} {
		regs := uncertainStoreRegisters(opcode)
		regs.ram.values.write(0x810, fullyKnown(0x55))
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0x6000,
		}
		result := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, knownByte{
			value: 0x55,
			mask:  0xfd,
		}, result.ram.read(0x810), "opcode %02X", opcode)
		assert.True(t, result.ram.written.contains(0x810))
	}
}

func TestUncertainStoreKeepsBankSelector(t *testing.T) {
	for _, before := range []byte{0, 2} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{
			0xa9, before, 0x85, 0x93, 0xa9, 0, 0x91, 0x10,
			0xa5, 0x93, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
		})
		for bank := range 4 {
			cart.PRG[bank*0x2000] = 0x60
		}

		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
		assert.Equal(t, before != 0, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		if before == 0 {
			assert.False(t, markedEntry(mem, ex, lowerBank(0x2000), 0x8000))
			assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
		}
	}
}

func uncertainStoreRegisters(opcode byte) registers {
	regs := registers{
		a: fullyKnown(0x57),
	}
	switch opcode {
	case 0x94:
		regs.y = regs.a
	case 0x96:
		regs.x = regs.a
	}

	return regs
}
