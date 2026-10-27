package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestBankWriteKeepsGuessedCodeSpeculative(t *testing.T) {
	for _, known := range []bool{false, true} {
		ex := writeOriginExplorer(t, known, []byte{0xa9, 0x42, 0x60}, false)
		found := false
		for _, view := range ex.results().Views {
			if view.Bank != 1 {
				continue
			}
			found = true
			assert.Equal(t, known, slices.Contains(view.KnownCode, uint16(0x8005)))
			assert.Equal(t, !known, slices.Contains(view.Speculative, uint16(0x8005)))
		}
		assert.True(t, found)
	}
}

func TestGuessedBankWriteRequiresPlausibleContinuation(t *testing.T) {
	for _, continuation := range [][]byte{{0x83, 1, 0x60}, {0xa9, 0x42, 0x83, 1, 0x60}} {
		for _, known := range []bool{false, true} {
			for _, hinted := range []bool{false, true} {
				ex := writeOriginExplorer(t, known, continuation, hinted)
				found := false
				for _, view := range ex.results().Views {
					if view.Bank == 1 && slices.Contains(view.Code, uint16(0x8005)) {
						found = true
					}
				}
				assert.Equal(t, known || hinted, found)
			}
		}
	}
}

func writeOriginExplorer(t *testing.T, known bool, continuation []byte, hinted bool) *mappingExplorer {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 7,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0xa9, 1, 0x8d, 0, 0x80, 0x60})
	copy(cart.PRG[0x8005:], continuation)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state := mem.PowerOn()
	if known {
		state, _ = mem.Write(state, 0x8000, 0)
	}
	hints := mapper.ExplorationHints{}
	if hinted {
		hints.CodeHint = func(address uint16) program.OffsetType {
			if address == 0x8005 {
				return program.CodeOffset
			}
			return program.UnknownOffset
		}
	}
	ex := newMappingExplorer(mem, hints, false)
	ex.enqueue(flowLocation{
		context: rootContext,
		state:   state,
		pc:      0x8000,
	}, registers{})
	assert.NoError(t, ex.explore(t.Context()))
	return ex
}
