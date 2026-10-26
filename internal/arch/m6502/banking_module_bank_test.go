package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestModuleBankRequiresTheSameSelector(t *testing.T) {
	for _, number := range []uint16{4, 7, 9} {
		cart := &cartridge.Cartridge{
			Mapper: number,
			PRG:    make([]byte, 0x10000),
		}
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		state := mem.PowerOn()
		var handled bool
		switch number {
		case 4:
			state, handled = mem.Write(state, 0x8000, 6)
			assert.True(t, handled)
			state, handled = mem.Write(state, 0x8001, 0)

		case 7:
			state, handled = mem.Write(state, 0x9000, 0)

		default:
			state, handled = mem.Write(state, 0xa000, 0)
		}

		assert.True(t, handled)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		assert.True(t, ex.sameModuleBank(state, 0xe100, 0xe200))
		assert.Equal(t, number == 7, ex.sameModuleBank(state, 0x8000, 0xa000))
		assert.Equal(t, number == 7, ex.sameModuleBank(state, 0xe100, 0x8000))
	}
}

func TestJumpVectorsDoNotInferAnIndependentBankTarget(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], []byte{0x6c, 0x13, 0, 0x4c, 0, 0x80, 0x4c, 0x10, 0x80})
	cart.PRG[0] = 0x60
	cart.PRG[0x10] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state, handled := mem.Write(mem.PowerOn(), 0x8000, 6)
	assert.True(t, handled)
	state, handled = mem.Write(state, 0x8001, 0)
	assert.True(t, handled)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	regs := registers{}
	regs.ram.write(0x13, fullyKnown(3))
	ex.enqueue(flowLocation{
		context: rootContext,
		state:   state,
		pc:      0xe100,
	}, regs)
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
}
