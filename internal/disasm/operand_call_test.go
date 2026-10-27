package disasm

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMBankCallWaitsForUnparsedOperandOwner(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0xa9, 3, 0x85, 0x10, 0x20, 0, 0xe1, 0xea, 0xea, 0xea, 0xa9, 0xea, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x20, 0x0b, 0x80, 0x60})
	cart.PRG[0x600b] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state, handled := dis.mapper.Write(dis.mapper.PowerOn(), 0xa000, 0)
	assert.True(t, handled)
	view := mapper.View{
		Bank:    0,
		Origin:  0x8000,
		State:   state,
		Mapping: dis.mapper.Mapping(state),
		Entries: []uint16{0x8000},
		Code: []uint16{
			0x8000, 0x8002, 0x8004, 0x8007, 0x8008, 0x8009, 0x800a, 0x800c,
			0xe100, 0xe102, 0xe105, 0xe108,
		},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[0].Offsets[0x0a].Code)
	assert.Empty(t, app.PRG[0].Offsets[0x0b].Code)
	assert.False(t, next.branchDestinations.Contains(0x800b))
}

func TestViewInitializationKeepsDeferredCallsAfterPrimaryEntries(t *testing.T) {
	for _, ownerKnown := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG, []byte{0xa9, 3, 0x85, 0x10, 0x20, 0, 0xe1, 0xea, 0xea, 0xea, 0xa9, 0xea, 0x60})
		copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x60})
		copy(cart.PRG[0xe100:], []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x20, 0x0b, 0x80, 0x60})
		cart.PRG[0x600b] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		state, _ := dis.mapper.Write(dis.mapper.PowerOn(), 0xa000, 0)
		view := mapper.View{
			Bank:     0,
			Origin:   0x8000,
			State:    state,
			Mapping:  dis.mapper.Mapping(state),
			Handlers: []uint16{0xe000},
			Entries:  []uint16{0x8000},
			Code:     []uint16{0x8000, 0x8002, 0x8004, 0x8007, 0x8008, 0x8009, 0x800a, 0x800c, 0xe100, 0xe102, 0xe105, 0xe108},
		}
		if !ownerKnown {
			view.Code = slices.DeleteFunc(view.Code, func(address uint16) bool { return address == 0x800a })
		}
		index := newExplorationIndex(mapper.Exploration{
			Views: []mapper.View{view},
		})
		next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
		assert.NoError(t, err)
		assert.NoError(t, next.discover(t.Context()))
		assert.Equal(t, "lda #$EA", next.mapper.OffsetInfo(0x800a).Code)
		assert.Empty(t, next.mapper.OffsetInfo(0x800b).Code)
		assert.False(t, next.branchDestinations.Contains(0x800b))
	}
}
