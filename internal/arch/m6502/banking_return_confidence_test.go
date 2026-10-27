package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestSpeculativeReturnKeepsTheCallerContinuation(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0x20, 0, 0xe1, 0xa9, 0x42, 0x60})
	copy(cart.PRG[0x2003:], []byte{0xa9, 0x33, 0x60})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	caller, _ := mem.Write(mem.PowerOn(), 0xa000, 0)
	switched, _ := mem.Write(caller, 0xa000, 1)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.returnTo(returnSite{
		context: rootContext,
		state:   caller,
		pc:      0x8003,
	}, functionExit{
		state:       switched,
		speculative: true,
	}, registers{})
	assert.Empty(t, ex.results().Stops)
	assert.Len(t, ex.pending, 1)
	assert.True(t, ex.pending[0].location.speculative)
}

func TestSpeculativeSameBankReturnRequiresCodeEvidence(t *testing.T) {
	for _, hinted := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG, []byte{0x20, 0, 0xe1, 0x83, 1, 0x60})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		state, _ := mem.Write(mem.PowerOn(), 0xa000, 0)
		hints := mapper.ExplorationHints{}
		if hinted {
			hints.CodeHint = returnCodeHint
		}
		ex := newMappingExplorer(mem, hints, false)
		ex.returnTo(returnSite{
			context: rootContext,
			state:   state,
			pc:      0x8003,
		}, functionExit{
			state:       state,
			speculative: true,
		}, registers{})
		assert.Equal(t, hinted, len(ex.pending) > 0)
	}
}
