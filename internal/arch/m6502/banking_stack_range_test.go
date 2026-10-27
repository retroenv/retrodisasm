package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestPartialStoreKeepsLocalStack(t *testing.T) {
	for _, opcode := range []byte{0x9d, 0x99, 0x91} {
		for _, mirror := range []uint16{0, 0x800, 0x1000, 0x1800} {
			regs := registers{
				a: fullyKnown(0),
				x: knownByte{
					mask: 0xf0,
				},
				y: knownByte{
					mask: 0xf0,
				},
			}
			regs.stack = regs.stack.push(fullyKnown(2))
			ins := flowInstruction{
				op:      cpu6502.Opcodes[opcode],
				operand: mirror + 0xf0,
			}
			if opcode == 0x91 {
				ins.operand = 0x10
				regs.ram.values.write(0x10, knownByte{
					value: 0xf0,
					mask:  0xf0,
				})
				regs.ram.values.write(0x11, fullyKnown(byte(mirror>>8)))
				regs.y = fullyKnown(0)
			}

			assert.False(t, ins.mayWriteStack(regs), "opcode %02X mirror %04X", opcode, mirror)
			result := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, regs.stack, result.stack)
		}
	}
}

func TestPartialStorePreservesSavedBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 2, 0x48,
		0xad, 0x16, 0x40, 0x85, 0x10,
		0xa9, 5, 0x85, 0x11, 0xa0, 1, 0xa9, 0xff, 0x91, 0x10,
		0x68, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
	})
	for bank := range 4 {
		cart.PRG[bank*0x2000] = 0x60
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	for _, bank := range []int{0, 0x2000, 0x6000} {
		assert.False(t, markedEntry(mem, ex, lowerBank(bank), 0x8000))
	}
}

func TestPartialStoreCanOverwriteLocalStack(t *testing.T) {
	for _, opcode := range []byte{0x9d, 0x99, 0x91} {
		for _, mirror := range []uint16{0, 0x800, 0x1000, 0x1800} {
			index := knownByte{
				value: 0x10,
				mask:  0xf0,
			}
			regs := registers{
				x: index,
				y: index,
			}
			regs.stack = regs.stack.push(fullyKnown(2))
			ins := flowInstruction{
				op:      cpu6502.Opcodes[opcode],
				operand: mirror + 0xf0,
			}
			if opcode == 0x91 {
				ins.operand = 0x10
				regs.ram.values.write(0x10, knownByte{
					value: 0xf0,
					mask:  0xf0,
				})
				regs.ram.values.write(0x11, fullyKnown(byte(mirror>>8)))
			}

			assert.True(t, ins.mayWriteStack(regs), "opcode %02X mirror %04X", opcode, mirror)
			result := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, unknownStack(), result.stack)
		}
	}
}
