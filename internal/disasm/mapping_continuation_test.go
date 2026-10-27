package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGuessedCallDefersStoppedContinuation(t *testing.T) {
	for _, protected := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xa9, 0x8d, 0x5f, 4, 0x60})
		cart.PRG[0x2900] = 0x60
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		state := dis.mapper.PowerOn()
		view := mapper.View{
			Bank:        7,
			Origin:      0xe000,
			State:       state,
			Mapping:     dis.mapper.Mapping(state),
			Speculative: []uint16{0xe100},
			Code:        []uint16{0xe100, 0xa900},
		}
		if protected {
			view.Entries = []uint16{0xe102}
		}

		index := newExplorationIndex(mapper.Exploration{
			Views: []mapper.View{view},
		})
		next, err := dis.newViewAnalysis(t.Context(), view, index, []uint16{0xe100})
		assert.NoError(t, err)
		assert.NoError(t, next.discover(t.Context()))
		info := next.mapper.OffsetInfo(0xe103)
		assert.Equal(t, !protected, info.Code != "")
		if protected {
			assert.Equal(t, []byte{0xa9, 0x8d}, next.mapper.OffsetInfo(0xe102).Data)
		} else {
			assert.Equal(t, []byte{0x8d, 0x5f, 4}, info.Data)
			assert.True(t, info.IsType(program.CodeOffset))
			assert.False(t, info.IsType(program.CodeAsData))
		}
	}
}
