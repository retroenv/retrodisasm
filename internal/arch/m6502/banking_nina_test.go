package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestNINAStoreUpdatesBankAndRAM(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 34,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x10000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	for _, opcode := range []byte{0x8d, 0x8e, 0x8c} {
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		regs := registers{
			a: fullyKnown(0x81),
			x: fullyKnown(0x81),
			y: fullyKnown(0x81),
		}
		ex.executeInstruction(flowWork{
			location: flowLocation{
				context: rootContext,
				state:   mem.Snapshot(),
				pc:      0x8000,
			},
			registers: regs,
		}, flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0x7ffd,
			size:    3,
		})
		assert.Len(t, ex.pending, 1)
		next := ex.pending[0]
		assert.Equal(t, 0x8000, mem.Mapping(next.location.state)[4])
		assert.Equal(t, fullyKnown(0x81), next.registers.ram.read(0x27fd))
		assert.Equal(t, regs.a, next.registers.a)
		assert.Equal(t, regs.nz, next.registers.nz)
		assert.Equal(t, knownByte{}, regs.ram.read(0x27fd))
	}
}

func TestNINAModifyUpdatesBankAndRAM(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 34,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x10000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	for _, test := range []struct {
		opcode byte
		want   byte
	}{
		{
			opcode: 0xee,
			want:   0x81,
		},
		{
			opcode: 0xce,
			want:   0x7f,
		},
		{
			opcode: 0x0e,
			want:   0,
		},
		{
			opcode: 0x4e,
			want:   0x40,
		},
		{
			opcode: 0x2e,
			want:   1,
		},
		{
			opcode: 0x6e,
			want:   0xc0,
		},
	} {
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		regs := registers{
			carry: fullyKnown(1),
		}
		regs.ram.write(0x27fd, fullyKnown(0x80))
		ex.executeInstruction(flowWork{
			location: flowLocation{
				context: rootContext,
				state:   mem.Snapshot(),
				pc:      0x8000,
			},
			registers: regs,
		}, flowInstruction{
			op:      cpu6502.Opcodes[test.opcode],
			operand: 0x7ffd,
			size:    3,
		})
		assert.Len(t, ex.pending, 1)
		next := ex.pending[0]
		assert.Equal(t, int(test.want&1)*0x8000, mem.Mapping(next.location.state)[4])
		assert.Equal(t, fullyKnown(test.want), next.registers.ram.read(0x27fd))
		assert.Equal(t, fullyKnown(test.want), next.registers.nz)
	}
}

func TestNINAUnknownModifyForgetsBank(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, &cartridge.Cartridge{
		Mapper: 34,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.executeInstruction(flowWork{
		location: flowLocation{
			context: rootContext,
			state:   mem.Snapshot(),
			pc:      0x8000,
		},
	}, flowInstruction{
		op:      cpu6502.Opcodes[0xee],
		operand: 0x7ffd,
		size:    3,
	})
	assert.Len(t, ex.pending, 1)
	assert.Equal(t, -1, mem.Mapping(ex.pending[0].location.state)[4])
}
