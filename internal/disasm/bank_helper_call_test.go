package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestBankHelperCallWaitsForTheOperandOwner(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{
			name: "direct helper",
			code: []byte{0x20, 0, 0xe1, 0x20, 1, 0x80, 0x60},
		},
		{
			name: "conditional path after helper",
			code: []byte{0x20, 0, 0xe1, 0xd0, 3, 0x20, 1, 0x80, 0x60},
		},
		{
			name: "intervening helper",
			code: []byte{0x20, 0, 0xe1, 0x20, 0, 0xe3, 0x20, 1, 0x80, 0x60},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 111,
				PRG:    make([]byte, 0x10000),
			}
			for _, base := range []int{0, 0x8000} {
				copy(cart.PRG[base+0x6000:], test.code)
				copy(cart.PRG[base+0x6100:], []byte{0xa0, 0, 0x20, 0, 0xe2, 0x60})
				copy(cart.PRG[base+0x6200:], []byte{0x98, 0x8d, 0, 0x50, 0x60})
				cart.PRG[base+0x6300] = 0x60
			}
			copy(cart.PRG[0x8000:], []byte{0xa9, 0xea, 0x60})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			state, _ := dis.mapper.Write(dis.mapper.PowerOn(), 0x5000, 1)
			view := mapper.View{
				Bank:     1,
				Origin:   0x8000,
				State:    state,
				Mapping:  dis.mapper.Mapping(state),
				Handlers: []uint16{0xe000},
				Entries:  []uint16{0x8000},
			}
			index := newExplorationIndex(mapper.Exploration{
				Views: []mapper.View{view},
			})
			next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
			assert.NoError(t, err)
			assert.NoError(t, next.discover(t.Context()))
			assert.Equal(t, "lda #$EA", next.mapper.OffsetInfo(0x8000).Code)
			assert.Empty(t, next.mapper.OffsetInfo(0x8001).Code)
			assert.False(t, next.branchDestinations.Contains(0x8001))
		})
	}
}

func TestUnexploredCallRejectsIOInstructionTarget(t *testing.T) {
	for _, analyzed := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{0x20, 4, 0xe1, 0x60})
		copy(cart.PRG[0xe100:], []byte{0xa9, 0x22, 0x8d, 6, 0x20, 0xa9, 0x28, 0x60})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		state := dis.mapper.PowerOn()
		view := mapper.View{
			Bank:     7,
			Origin:   0xe000,
			State:    state,
			Mapping:  dis.mapper.Mapping(state),
			Handlers: []uint16{0xe000},
			Entries:  []uint16{0xe100},
		}
		if analyzed {
			view.Code = []uint16{0xe104}
			view.KnownCode = view.Code
		}
		index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
		next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
		assert.NoError(t, err)
		_, err = next.analyze(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, []byte{0x8d, 6, 0x20}, next.mapper.OffsetInfo(0xe102).Data)
		assert.NotEmpty(t, next.mapper.OffsetInfo(0xe102).Code)
		assert.Equal(t, "lda #$28", next.mapper.OffsetInfo(0xe105).Code)
		assert.False(t, next.IsKnownExploredOpcode(0xe104))
		assert.False(t, next.IsExploredOpcode(0xe104))
		assert.Empty(t, next.mapper.OffsetInfo(0xe104).Code)
		assert.Contains(t, next.mapper.OffsetInfo(0xe000).Code, "+2")
	}
}

func TestRelativeBranchKeepsDistanceToRejectedEntry(t *testing.T) {
	for _, format := range []struct {
		assembler string
		code      string
	}{
		{assembler: assembler.Ca65, code: "bne *-16"},
		{assembler: assembler.Asm6, code: "bne $-16"},
		{assembler: assembler.Nesasm, code: "bne *-16"},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe010:], []byte{0x20, 6, 0x20})
		copy(cart.PRG[0xe020:], []byte{0xd0, 0xee, 0x60})
		dis := testProgram(t, options.NewDisassembler(format.assembler, "nes"), cart, nil)
		state := dis.mapper.PowerOn()
		view := mapper.View{
			Bank:    7,
			Origin:  0xe000,
			State:   state,
			Mapping: dis.mapper.Mapping(state),
			Entries: []uint16{0xe010, 0xe020},
		}
		index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
		next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
		assert.NoError(t, err)
		_, err = next.analyze(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, format.code, next.mapper.OffsetInfo(0xe020).Code)
	}
}
