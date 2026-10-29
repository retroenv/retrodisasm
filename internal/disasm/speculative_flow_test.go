package disasm

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestConditionalFallbackKeepsFallthroughPastProtectedTarget(t *testing.T) {
	for _, branch := range []byte{0x10, 0x30, 0x50, 0x70, 0x90, 0xb0, 0xd0, 0xf0} {
		for _, retained := range []bool{false, true} {
			t.Run(fmt.Sprintf("%02X/retained%v", branch, retained), func(t *testing.T) {
				cart := newNROMCartridge()
				code := bytes.Repeat([]byte{0xea}, 0x20)
				code[0] = 0x60
				copy(code[8:], []byte{0xc9, 0x98})
				copy(code[0x10:], []byte{branch, 0xf7, 0x29, 0x42, 0x60})
				dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
				if retained {
					dis.retained = []uint16{0x8008}
				} else {
					dis.speculative = []uint16{0x8008}
				}
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				bank := app.PRG[0]
				assert.Equal(t, "cmp #$98", bank.Offsets[8].Code)
				assert.Equal(t, []byte{0xc9, 0x98}, bank.Offsets[8].Data)
				assert.Equal(t, []byte{branch, 0xf7}, bank.Offsets[0x10].Data)
				assert.NotEmpty(t, bank.Offsets[0x10].Code)
				assert.Equal(t, "and #$42", bank.Offsets[0x12].Code)
				assert.Equal(t, "rts", bank.Offsets[0x14].Code)
				assert.False(t, dis.branchDestinations.Contains(0x8009))
			})
		}
	}
}

func TestConditionalFallbackKeepsKnownOperandProtected(t *testing.T) {
	cart := newNROMCartridge()
	code := make([]byte, 0x20)
	copy(code, []byte{0xc9, 0x98, 0x60})
	copy(code[0x10:], []byte{0xd0, 0xef, 0x29, 0x42, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
	dis.knownExplored = set.NewFromSlice([]uint64{codeKey(0, 0x8000)})
	dis.speculative = []uint16{0x8010}
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "cmp #$98", app.PRG[0].Offsets[0].Code)
	assert.Equal(t, []byte{0xc9, 0x98}, app.PRG[0].Offsets[0].Data)
	assert.False(t, app.PRG[0].Offsets[0x10].IsType(program.CodeOffset))
	assert.Empty(t, app.PRG[0].Offsets[0x12].Code)
	assert.False(t, dis.branchDestinations.Contains(0x8001))
}

func TestConditionalFallbackRejectsNonJoiningOperand(t *testing.T) {
	for _, test := range []struct {
		name  string
		owner []byte
	}{
		{
			name:  "return",
			owner: []byte{0xc9, 0x60},
		},
		{
			name:  "two-byte target",
			owner: []byte{0xc9, 0xa9},
		},
		{
			name:  "unofficial target",
			owner: []byte{0xc9, 0x02},
		},
		{
			name:  "three-byte owner",
			owner: []byte{0xad, 0x98, 0xea},
		},
		{
			name:  "RAM operand",
			owner: []byte{0xa5, 0x98},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := newNROMCartridge()
			code := bytes.Repeat([]byte{0xea}, 0x20)
			code[0] = 0x60
			copy(code[8:], test.owner)
			copy(code[0x10:], []byte{0xd0, 0xf7, 0x29, 0x42, 0x60})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			dis.speculative = []uint16{0x8008}
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, test.owner, app.PRG[0].Offsets[8].Data)
			assert.False(t, app.PRG[0].Offsets[0x10].IsType(program.CodeOffset))
			assert.Empty(t, app.PRG[0].Offsets[0x12].Code)
			assert.False(t, dis.branchDestinations.Contains(0x8009))
		})
	}
}

func TestConditionalFallbackChecksLoopBody(t *testing.T) {
	for _, test := range []struct {
		name string
		body []byte
		want bool
	}{
		{
			name: "return",
			body: []byte{0x60},
		},
		{
			name: "external conditional edge",
			body: []byte{0xd0, 0x20},
		},
		{
			name: "internal conditional edge",
			body: []byte{0xd0, 0xfd},
			want: true,
		},
		{
			name: "unofficial body",
			body: []byte{0x02},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := newNROMCartridge()
			code := bytes.Repeat([]byte{0xea}, 0x20)
			code[0] = 0x60
			copy(code[8:], []byte{0xc9, 0x98})
			copy(code[0xa:], test.body)
			copy(code[0x10:], []byte{0xd0, 0xf7, 0x29, 0x42, 0x60})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			dis.speculative = []uint16{0x8008, 0x8010}
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, "cmp #$98", app.PRG[0].Offsets[8].Code)
			assert.Equal(t, test.want, app.PRG[0].Offsets[0x10].IsType(program.CodeOffset))
			assert.Equal(t, test.want, app.PRG[0].Offsets[0x12].Code != "")
			assert.False(t, dis.branchDestinations.Contains(0x8009))
		})
	}
}

func TestFallbackEntriesKeepCompleteInstructionPaths(t *testing.T) {
	for _, kind := range []string{"speculative", "retained"} {
		t.Run(kind, func(t *testing.T) {
			cart := newNROMCartridge()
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
		cart := newBankedCartridge(mmc2Mapper)
		cart.PRG[0xe000] = 0x60
		copy(cart.PRG[0xe100:], []byte{0xbd, 3, 0xe1, 0xea, 0x60})
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		dis := newNESTestProgram(t, cart)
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
		next := newTestViewAnalysis(t, dis, view, view)
		app, err := next.analyze(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, explored, app.PRG[7].Offsets[0x103].Code == "nop")
		assert.Equal(t, explored, app.PRG[7].Offsets[0x104].Code == "rts")
	}
}

func TestViewLateCallsKeepParsedInstructions(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	copy(cart.PRG[0xe000:], []byte{0xa2, 0xff, 0x8e, 0x33, 0x60, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa2, 0x42, 0x60})
	copy(cart.PRG[0xe020:], []byte{0xea, 0xea, 0xea, 0xea, 0xea, 0x20, 4, 0xe0, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := newNESTestProgram(t, cart)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:    7,
		Origin:  0xe000,
		State:   state,
		Mapping: dis.mapper.Mapping(state),
		Calls:   []uint16{0xe010, 0xe020},
		Entries: []uint16{0xe000},
	}
	next := newTestViewAnalysis(t, dis, view)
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
	cart := newBankedCartridge(mmc2Mapper)
	cart.PRG[0xe000] = 0x40
	copy(cart.PRG[0xe100:], []byte{0xa9, 7, 0x8d, 1, 0x20, 0x40})
	copy(cart.PRG[0xfffa:], []byte{0, 0xe1, 0, 0xe0, 0, 0xe0})
	dis := newNESTestProgram(t, cart)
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
	next := newTestViewAnalysis(t, dis, view)
	app, err := next.analyze(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []byte{0x8d, 1, 0x20}, app.PRG[7].Offsets[0x102].Data)
	assert.NotEmpty(t, app.PRG[7].Offsets[0x102].Code)
	assert.Equal(t, "", app.PRG[7].Offsets[0x104].Code)
	assert.False(t, next.branchDestinations.Contains(0xe104))
}
