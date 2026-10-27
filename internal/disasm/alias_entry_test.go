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

type aliasEntryTest struct {
	name       string
	called     bool
	raw        bool
	owner      bool
	targetType program.OffsetType
	want       bool
}

func TestSelectedOriginKeepsCalledCodeFromAnotherView(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0x2000] = 0x60
	copy(cart.PRG[0x2010:], []byte{0xa2, 0, 0xbd, 0x12, 0x62, 0xf0, 3, 0xa9, 1, 0x60, 0xa9, 2, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	state, _ := dis.mapper.Write(dis.mapper.PowerOn(), 0x8000, 6)
	state, _ = dis.mapper.Write(state, 0x8001, 1)
	state, _ = dis.mapper.Write(state, 0x8000, 7)
	state, _ = dis.mapper.Write(state, 0x8001, 1)
	views := []mapper.View{
		{
			Bank:        1,
			Origin:      0x8000,
			State:       state,
			Mapping:     dis.mapper.Mapping(state),
			Calls:       []uint16{0x8010},
			Speculative: []uint16{0x8010},
			Code:        []uint16{0x8010, 0x8012, 0x8015, 0x8017, 0x8019, 0x801a, 0x801c},
		},
		{
			Bank:      1,
			Origin:    0xa000,
			State:     state,
			Mapping:   dis.mapper.Mapping(state),
			Entries:   []uint16{0xa000},
			Hints:     []uint16{0xa000},
			Code:      []uint16{0xa000},
			KnownCode: []uint16{0xa000},
			Known:     1,
		},
	}
	exploration := mapper.Exploration{
		Views: views,
	}
	app, err := dis.mergeViews(t.Context(), exploration, newExplorationIndex(exploration))
	assert.NoError(t, err)
	bank := app.PRG[1]
	assert.Equal(t, uint16(0xa000), bank.BaseAddress)
	assert.Equal(t, "ldx #$00", bank.Offsets[0x10].Code)
	assert.Equal(t, []byte{0xbd, 0x12, 0x62}, bank.Offsets[0x12].Data)
	assert.Equal(t, []byte{0xf0, 3}, bank.Offsets[0x15].Data)
	assert.Equal(t, "lda #$02", bank.Offsets[0x1a].Code)
	assert.Equal(t, "beq "+bank.Offsets[0x1a].Label, bank.Offsets[0x15].Code)
}

func TestAliasEntriesKeepExistingRecords(t *testing.T) {
	for _, test := range []aliasEntryTest{
		{
			name:   "called entry fills a gap",
			called: true,
			want:   true,
		},
		{
			name: "ordinary instruction is not an entry",
		},
		{
			name:   "raw source has no decoded instruction",
			called: true,
			raw:    true,
		},
		{
			name:   "existing operand keeps its owner",
			called: true,
			owner:  true,
		},
		{
			name:       "pointer record stays data",
			called:     true,
			targetType: program.FunctionReference,
		},
		{
			name:       "raw instruction stays intact",
			called:     true,
			targetType: program.CodeAsData,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			merger, bank := aliasEntryMerger(t, test)
			entries := merger.aliasEntries(bank)
			if test.want {
				assert.Equal(t, []uint16{0xa001}, entries)
			} else {
				assert.Empty(t, entries)
			}
		})
	}
}

func aliasEntryMerger(t *testing.T, test aliasEntryTest) (*programMerger, *program.PRGBank) {
	t.Helper()
	data := []byte{0xa9, 0xa2, 0, 0x60}
	low := mergeProgram(mergeBank(0, 0x8000, 0, data))
	high := mergeProgram(mergeBank(0, 0xa000, 0, data))
	setCode(low.PRG[0], 1, "ldx #$00", 2)
	if test.called {
		low.PRG[0].Offsets[1].SetType(program.CallDestination)
	}
	if test.raw {
		low.PRG[0].Offsets[1].SetType(program.CodeAsData)
	}
	if test.owner {
		setCode(high.PRG[0], 0, "lda #$A2", 2)
	}
	high.PRG[0].Offsets[1].SetType(test.targetType)
	merger := newProgramMerger()
	merger.add(low, viewKey(0, 0x8000), 0, 0)
	merger.add(high, viewKey(0, 0xa000), 0, 1)

	return merger, high.PRG[0]
}
