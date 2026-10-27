package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestInlineReaderResumesAfterAdjustedReturn(t *testing.T) {
	for _, evidence := range []struct {
		hinted   bool
		executed bool
		analyzed bool
	}{
		{},
		{analyzed: true},
		{hinted: true},
		{executed: true},
	} {
		for _, size := range []byte{2, 3, 7} {
			cart := adjustedInlineReaderCart(size)
			continuation := uint16(0xe103) + uint16(size)
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			state := dis.mapper.PowerOn()
			view := mapper.View{
				Bank:        7,
				Origin:      0xe000,
				State:       state,
				Mapping:     dis.mapper.Mapping(state),
				Speculative: []uint16{0xe100, 0xe104},
				Code:        []uint16{0xe100, 0xe104},
			}
			if evidence.analyzed {
				view.KnownCode = []uint16{0xe104}
			}
			index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
			next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
			assert.NoError(t, err)
			if evidence.hinted {
				next.mapper.OffsetInfo(0xe103).CodeHint = program.CodeOffset
			}
			if evidence.executed {
				next.executed = &executedCode{
					opcodes: set.NewFromSlice([]int{0xe103}),
				}
			}
			assert.NoError(t, next.discover(t.Context()))
			if evidence.hinted || evidence.executed {
				assert.Equal(t, "sec", next.mapper.OffsetInfo(0xe103).Code)
				continue
			}
			for i := range uint16(size) {
				info := next.mapper.OffsetInfo(0xe103 + i)
				assert.Empty(t, info.Code)
				assert.True(t, info.IsType(program.DataOffset))
			}
			assert.Equal(t, "lda #$01", next.mapper.OffsetInfo(continuation).Code)
		}
	}
}

func adjustedInlineReaderCart(size byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xe3, 0x38, 0xac})
	continuation := uint16(0xe103) + uint16(size)
	copy(cart.PRG[continuation:], []byte{0xa9, 1, 0x60})
	copy(cart.PRG[0xe300:], []byte{
		0x68, 0x85, 0x20, 0x68, 0x85, 0x21,
		0xa8, 0xa5, 0x20, 0x18, 0x69, size, 0xaa,
		0x90, 1, 0xc8, 0x98, 0x48, 0x8a, 0x48,
		0xa0, 1, 0xb1, 0x20, 0x60,
	})

	return cart
}

func TestUnknownCallHelperKeepsOrdinaryContinuation(t *testing.T) {
	for _, target := range []uint16{0x20, 0x8100} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe100:], []byte{0x20, byte(target), byte(target >> 8), 0xa9, 1, 0x60})
		copy(cart.PRG[0x100:], []byte{
			0x68, 0x85, 0x20, 0x68, 0x85, 0x21,
			0xa8, 0xa5, 0x20, 0x18, 0x69, 2, 0xaa,
			0x90, 1, 0xc8, 0x98, 0x48, 0x8a, 0x48, 0x60,
		})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		state := dis.mapper.PowerOn()
		view := mapper.View{
			Bank:        7,
			Origin:      0xe000,
			State:       state,
			Mapping:     dis.mapper.Mapping(state),
			Speculative: []uint16{0xe100},
		}
		view.Mapping[4] = -1
		index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
		next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
		assert.NoError(t, err)
		assert.NoError(t, next.discover(t.Context()))
		assert.Equal(t, "lda #$01", next.mapper.OffsetInfo(0xe103).Code)
	}
}
