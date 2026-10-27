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

func TestInlineReaderKeepsDeferredReturnData(t *testing.T) {
	for _, hinted := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xe3, 0xa9, 0x42, 0xa9, 1, 0x60})
		copy(cart.PRG[0xe300:], []byte{
			0x68, 0x85, 0x20, 0x68, 0x85, 0x21,
			0xa0, 1, 0xb1, 0x20, 0x85, 0x10, 0xc8, 0xb1, 0x20, 0x85, 0x11,
			0xa5, 0x21, 0x48, 0xa5, 0x20, 0x18, 0x69, 2, 0x48, 0x60,
		})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		state := dis.mapper.PowerOn()
		view := mapper.View{
			Bank:        7,
			Origin:      0xe000,
			State:       state,
			Mapping:     dis.mapper.Mapping(state),
			Speculative: []uint16{0xe100, 0xe105},
			Code:        []uint16{0xe100, 0xe105, 0xe107, 0xe300},
		}
		index := newExplorationIndex(mapper.Exploration{
			Views: []mapper.View{view},
		})
		next, err := dis.newViewAnalysis(t.Context(), view, index, []uint16{0xe100})
		assert.NoError(t, err)
		if hinted {
			next.mapper.OffsetInfo(0xe103).CodeHint = program.CodeOffset
		}

		assert.NoError(t, next.discover(t.Context()))
		assert.Equal(t, hinted, next.mapper.OffsetInfo(0xe103).Code != "")
		assert.Equal(t, "lda #$01", next.mapper.OffsetInfo(0xe105).Code)
	}
}
