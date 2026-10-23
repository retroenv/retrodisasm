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

func TestFallbackEntriesKeepCompleteInstructionPaths(t *testing.T) {
	for _, kind := range []string{"speculative", "retained"} {
		t.Run(kind, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
				CHR: make([]byte, 0x2000),
			}
			code := make([]byte, 0x40)
			code[0] = 0x60
			copy(code[0x10:], []byte{0xa2, 0xff, 0x8e, 0x33, 0x60, 0x60})
			copy(code[0x20:], []byte{0x4c, 0x14, 0x80})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			entries := []uint16{0x8010, 0x8014, 0x8020}
			if kind == "speculative" {
				dis.speculative = entries
			} else {
				dis.retained = entries
			}
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, "stx a:$6033", app.PRG[0].Offsets[0x12].Code)
			assert.Equal(t, []byte{0x8e, 0x33, 0x60}, app.PRG[0].Offsets[0x12].Data)
			assert.Equal(t, "", app.PRG[0].Offsets[0x14].Code)
			assert.True(t, app.PRG[0].Offsets[0x20].IsType(program.DataOffset))
			assert.Equal(t, "", app.PRG[0].Offsets[0x20].Code)
			assert.False(t, dis.branchDestinations.Contains(0x8014))
			assert.Empty(t, dis.protectedOperands)
		})
	}
}

func TestSpeculativeFlowUsesExploredCodeEvidence(t *testing.T) {
	for _, explored := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		cart.PRG[0xe000] = 0x60
		copy(cart.PRG[0xe100:], []byte{0xbd, 3, 0xe1, 0xea, 0x60})
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		state := dis.mapper.PowerOn()
		view := mapper.View{
			Bank:        7,
			Origin:      0xe000,
			State:       state,
			Mapping:     dis.mapper.Mapping(state),
			Entries:     []uint16{0xe000},
			Speculative: []uint16{0xe100},
		}
		if explored {
			view.Code = []uint16{0xe100, 0xe103, 0xe104}
		}
		index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
		next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
		assert.NoError(t, err)
		app, err := next.analyze(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, explored, app.PRG[7].Offsets[0x103].Code == "nop")
		assert.Equal(t, explored, app.PRG[7].Offsets[0x104].Code == "rts")
	}
}

func TestViewLateCallsKeepParsedInstructions(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa2, 0xff, 0x8e, 0x33, 0x60, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa2, 0x42, 0x60})
	copy(cart.PRG[0xe020:], []byte{0xea, 0xea, 0xea, 0xea, 0xea, 0x20, 4, 0xe0, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:    7,
		Origin:  0xe000,
		State:   state,
		Mapping: dis.mapper.Mapping(state),
		Calls:   []uint16{0xe010, 0xe020},
		Entries: []uint16{0xe000},
	}
	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "stx a:$6033", app.PRG[7].Offsets[2].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[4].Code)
	assert.Equal(t, "ldx #$42", app.PRG[7].Offsets[0x10].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[0x25].Code)
	assert.False(t, next.branchDestinations.Contains(0xe004))
	assert.Empty(t, next.protectedOperands)
}

func TestViewQueuedCallsKeepVectorInstructions(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x40
	copy(cart.PRG[0xe100:], []byte{0xa9, 7, 0x8d, 1, 0x20, 0x40})
	copy(cart.PRG[0xfffa:], []byte{0, 0xe1, 0, 0xe0, 0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:     7,
		Origin:   0xe000,
		State:    state,
		Mapping:  dis.mapper.Mapping(state),
		Calls:    []uint16{0xe104},
		Handlers: []uint16{0xe100},
		Entries:  []uint16{0xe100},
	}
	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []byte{0x8d, 1, 0x20}, app.PRG[7].Offsets[0x102].Data)
	assert.NotEmpty(t, app.PRG[7].Offsets[0x102].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[0x104].Code)
	assert.False(t, next.branchDestinations.Contains(0xe104))
}
