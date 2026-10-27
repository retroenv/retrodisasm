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

func TestMappingRoundKeepsKnownEntries(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{
		Entries:     []uint16{0x9f40},
		Calls:       []uint16{0x8100, 0x8200, 0x8400},
		Speculative: []uint16{0x8200, 0x8400},
	}}
	current := mapper.View{
		Entries:     []uint16{0x8300},
		Calls:       []uint16{0x8100, 0x8200},
		Speculative: []uint16{0x8100, 0x8200, 0x9f40},
	}
	retained := previous.retainEntries(current)
	assert.Equal(t, []uint16{0x8100, 0x9f40}, retained.Retained)
	assert.Equal(t, []uint16{0x8300}, retained.Entries)
	assert.Equal(t, []uint16{0x8100, 0x8200}, retained.Calls)
	assert.Equal(t, current.Speculative, retained.Speculative)
	assert.Equal(t, []uint16{0x8400}, retained.RetainedSpeculative)
	assert.Equal(t, []uint16{0x8100, 0x8200, 0x9f40}, current.Speculative)
	assert.Equal(t, []uint16{0x9f40}, previous.view.Entries)
	previous.view = retained
	retained = previous.retainEntries(mapper.View{})
	assert.Equal(t, []uint16{0x8100, 0x8300, 0x9f40}, retained.Retained)
	assert.Equal(t, []uint16{0x8200, 0x8400}, retained.RetainedSpeculative)
	assert.Empty(t, retained.Calls)
	withoutRetained := retained
	withoutRetained.Retained = nil
	assert.False(t, (viewDiscovery{view: retained}).matches(withoutRetained, nil))
	withoutRetained = retained
	withoutRetained.RetainedSpeculative = nil
	assert.False(t, (viewDiscovery{view: retained}).matches(withoutRetained, nil))
}

func TestRetainedEntriesFillGapsWithoutSplittingCode(t *testing.T) {
	cart := &cartridge.Cartridge{
		PRG: make([]byte, 0x8000),
		CHR: make([]byte, 0x2000),
	}
	code := make([]byte, 0x40)
	copy(code, []byte{0xa9, 0xea, 0x60})
	copy(code[0x10:], []byte{0xa9, 0x42, 0x60})
	copy(code[0x20:], []byte{0x4c, 1, 0x80})
	copy(code[0x30:], []byte{0xa9, 0x43, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
	dis.retained = []uint16{0x8001, 0x8010, 0x8020, 0x8030}
	dis.mapper.OffsetInfo(0x8010).SetType(program.DataOffset)
	dis.mapper.OffsetInfo(0x8030).CodeHint = program.DataOffset
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[0].Offsets[0].Code)
	assert.Equal(t, "", app.PRG[0].Offsets[1].Code)
	assert.Equal(t, "lda #$42", app.PRG[0].Offsets[0x10].Code)
	assert.Equal(t, "", app.PRG[0].Offsets[0x30].Code)
	assert.False(t, dis.branchDestinations.Contains(0x8001))
	assert.Empty(t, dis.protectedOperands)
}

func TestMappingRoundKeepsKnownHandlers(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{
		Handlers: []uint16{0xe100, 0xe200},
	}}
	current := mapper.View{
		Handlers: []uint16{0xe100, 0xe300},
	}
	assert.False(t, previous.matches(current, nil))
	retained := previous.retainEntries(current)
	assert.Equal(t, []uint16{0xe100, 0xe200, 0xe300}, retained.Handlers)
	assert.Equal(t, []uint16{0xe100, 0xe300}, current.Handlers)
	assert.Equal(t, []uint16{0xe100, 0xe200}, previous.view.Handlers)
	assert.True(t, (viewDiscovery{view: retained}).matches(retained, nil))
}

func TestMappingRoundKeepsKnownInstructionEvidence(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa2, 0, 0xbd, 0x0a, 0xe0, 0xa9, 0, 0x8d, 0, 0x40, 0x60,
	})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	previous := viewDiscovery{view: mapper.View{
		KnownCode: []uint16{0xe000, 0xe002, 0xe005, 0xe007, 0xe00a},
	}}
	current := mapper.View{
		Bank:      7,
		Origin:    0xe000,
		State:     dis.mapper.PowerOn(),
		Mapping:   dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries:   []uint16{0xe000},
		Code:      []uint16{0xe000, 0xe002, 0xe005, 0xe007},
		KnownCode: []uint16{0xe000, 0xe002, 0xe005, 0xe007},
	}
	view := previous.retainEntries(current)
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "rts", app.PRG[7].Offsets[10].Code)
	assert.Equal(t, []uint16{0xe000, 0xe002, 0xe005, 0xe007}, current.KnownCode)
	assert.Equal(t, []uint16{0xe000, 0xe002, 0xe005, 0xe007, 0xe00a}, previous.view.KnownCode)
	assert.Equal(t, previous.view.KnownCode, view.KnownCode)
	assert.Equal(t, view.KnownCode, view.Code)
	assert.Len(t, view.KnownCode, view.Known)
	assert.Empty(t, view.Retained)
}

func TestExternalCallKeepsMappedEntryOperands(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0xea, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:      7,
		Origin:    0xe000,
		State:     dis.mapper.PowerOn(),
		Mapping:   dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries:   []uint16{0xe000},
		Calls:     []uint16{0xe001},
		Code:      []uint16{0xe000, 0xe001, 0xe002},
		KnownCode: []uint16{0xe000, 0xe001, 0xe002},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[7].Offsets[0].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[1].Code)
	assert.False(t, next.branchDestinations.Contains(0xe001))
}

func TestExternalCallsKeepEarlierReturnOperands(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x20, 0x20, 0xe0, 0xa9, 0xea, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa2, 0x42, 0x60})
	cart.PRG[0xe020] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:      7,
		Origin:    0xe000,
		State:     dis.mapper.PowerOn(),
		Mapping:   dis.mapper.Mapping(dis.mapper.PowerOn()),
		Calls:     []uint16{0xe000, 0xe004, 0xe010, 0xe020},
		Code:      []uint16{0xe000, 0xe003, 0xe004, 0xe005, 0xe010, 0xe012, 0xe020},
		KnownCode: []uint16{0xe000, 0xe003, 0xe004, 0xe005, 0xe010, 0xe012, 0xe020},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[7].Offsets[3].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[4].Code)
	assert.Equal(t, "ldx #$42", app.PRG[7].Offsets[0x10].Code)
	assert.False(t, next.branchDestinations.Contains(0xe004))
}

func TestHandlerCallKeepsUnparsedKnownOperands(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x8d, 0x2d, 7, 0x60})
	copy(cart.PRG[0xe100:], []byte{0x20, 4, 0xe0, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe1})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:      7,
		Origin:    0xe000,
		State:     dis.mapper.PowerOn(),
		Mapping:   dis.mapper.Mapping(dis.mapper.PowerOn()),
		Handlers:  []uint16{0xe100},
		Entries:   []uint16{0xe000},
		Calls:     []uint16{0xe004},
		Code:      []uint16{0xe000, 0xe002, 0xe004, 0xe005, 0xe100, 0xe103},
		KnownCode: []uint16{0xe000, 0xe002, 0xe005, 0xe100, 0xe103},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "sta a:$072D", app.PRG[7].Offsets[2].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[4].Code)
	assert.NotEmpty(t, app.PRG[7].Offsets[0x100].Code)
	assert.False(t, next.branchDestinations.Contains(0xe004))
}

func TestMappedEntriesKeepEarlierOperands(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xa9, 0xea, 0x60})
	copy(cart.PRG[0xe100:], []byte{0x20, 7, 0xe0, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:    7,
		Origin:  0xe000,
		State:   dis.mapper.PowerOn(),
		Mapping: dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries: []uint16{0xe000, 0xe100},
		Code:    []uint16{0xe000, 0xe001, 0xe002, 0xe003, 0xe004, 0xe005, 0xe006, 0xe007, 0xe008, 0xe100, 0xe103},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[7].Offsets[6].Code)
	assert.Empty(t, app.PRG[7].Offsets[7].Code)
	assert.False(t, next.branchDestinations.Contains(0xe007))
}

func TestNestedCallWaitsForPossibleOperandOwner(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0:], []byte{0x20, 0, 0xe1, 0xea, 0xea, 0xea, 0xa9, 0xea, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 3, 0x8d, 0, 0xa0, 0x20, 7, 0x80, 0x60})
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
		Code:    []uint16{0x8000, 0x8003, 0x8004, 0x8005, 0x8006, 0x8007, 0x8008, 0xe100, 0xe102, 0xe105, 0xe108},
	}
	index := newExplorationIndex(mapper.Exploration{Views: []mapper.View{view}})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)
	assert.NoError(t, next.discover(t.Context()))
	selection := next.arch.(callMappingChecker)
	assert.True(t, selection.CallSelectsOtherBank(0xe105, 0x8007))
	next.branchDestinations.Add(0xe102)
	assert.False(t, selection.CallSelectsOtherBank(0xe105, 0x8007))
	next.branchDestinations.Remove(0xe102)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[0].Offsets[6].Code)
	assert.Empty(t, app.PRG[0].Offsets[7].Code)
	assert.False(t, next.branchDestinations.Contains(0x8007))
}

func TestMappingRoundKeepsSpeculativePriority(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{
		Speculative: []uint16{0x8100, 0x8200, 0x8300, 0x8400, 0x8500, 0x8600, 0x8700, 0x8700},
	}}
	current := mapper.View{
		KnownCode:   []uint16{0x8100},
		Entries:     []uint16{0x8200},
		Handlers:    []uint16{0x8300},
		Calls:       []uint16{0x8400, 0x8500},
		Speculative: []uint16{0x8500},
		Retained:    []uint16{0x8600},
	}
	retained := previous.retainEntries(current)
	assert.Equal(t, []uint16{0x8500}, retained.Speculative)
	assert.Equal(t, []uint16{0x8700}, retained.RetainedSpeculative)
	assert.Equal(t, []uint16{0x8500}, current.Speculative)
	assert.Equal(t, current.Calls, retained.Calls)
}

func TestEarlierSpeculativeEntryKeepsStrongInstructions(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0xea, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa2, 0x42, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	previous := viewDiscovery{view: mapper.View{
		Speculative: []uint16{0xe001, 0xe010},
	}}
	view := previous.retainEntries(mapper.View{
		Bank:    7,
		Origin:  0xe000,
		State:   dis.mapper.PowerOn(),
		Mapping: dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries: []uint16{0xe000},
	})
	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[7].Offsets[0].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[1].Code)
	assert.Equal(t, "ldx #$42", app.PRG[7].Offsets[0x10].Code)
	assert.False(t, next.branchDestinations.Contains(0xe001))
}

func TestEarlierGuessFollowsCurrentSpeculativeCode(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xe0ff:], []byte{0xa2, 0xa9, 0xea, 0x60})
	copy(cart.PRG[0xe110:], []byte{0xa2, 0x42, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	previous := viewDiscovery{view: mapper.View{
		Speculative: []uint16{0xe0ff, 0xe101, 0xe110},
	}}
	view := previous.retainEntries(mapper.View{
		Bank:        7,
		Origin:      0xe000,
		State:       dis.mapper.PowerOn(),
		Mapping:     dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries:     []uint16{0xe000},
		Speculative: []uint16{0xe100},
	})
	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[7].Offsets[0x100].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[0x101].Code)
	assert.Equal(t, "ldx #$42", app.PRG[7].Offsets[0x110].Code)
}

func TestEarlierGuessDoesNotSeedNewExploration(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xe100:], []byte{0x20, 0, 0x80, 0x60})
	copy(cart.PRG[0xe200:], []byte{0x20, 0, 0x90, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:                7,
		Origin:              0xe000,
		State:               dis.mapper.PowerOn(),
		Mapping:             dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries:             []uint16{0xe000},
		Speculative:         []uint16{0xe100},
		RetainedSpeculative: []uint16{0xe200},
	}
	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	assert.NoError(t, next.discover(t.Context()))
	assert.False(t, next.historicalFlow)
	assert.Equal(t, []explorationDestination{{address: 0x8000, speculative: true}}, next.unexploredEntries())
	assert.NotEmpty(t, next.mapper.OffsetInfo(0xe200).Code)
}
