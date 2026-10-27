package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestModuleExportsPrecedeSpeculativeOperandSeeds(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x6c, 0x10, 0, 0x4c, 0, 0xe2, 0x4c, 0x10, 0xe2})
	copy(cart.PRG[0xe200:], []byte{0xa9, 0xea, 0x60})
	cart.PRG[0xe210] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:        7,
		Origin:      0xe000,
		State:       state,
		Mapping:     dis.mapper.Mapping(state),
		Handlers:    []uint16{0xe000},
		Code:        []uint16{0xe000},
		KnownCode:   []uint16{0xe000},
		Speculative: []uint16{0xe201},
	}
	index := newExplorationIndex(mapper.Exploration{
		Views: []mapper.View{view},
	})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "lda #$EA", next.mapper.OffsetInfo(0xe200).Code)
	assert.Empty(t, next.mapper.OffsetInfo(0xe201).Code)
	assert.Equal(t, "rts", next.mapper.OffsetInfo(0xe210).Code)
}
