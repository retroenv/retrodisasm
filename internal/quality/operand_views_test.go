package quality

import (
	"io"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestOperandConflictsKeepExecutedCPUAddress(t *testing.T) {
	bank := testBank(code(0xea))
	bank.Offsets[0].Code = "nop"
	loc := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	sample := Sample{
		OperandViews: []mapper.InstructionLocation{loc, loc},
	}
	app := &program.Program{
		PRG: []*program.PRGBank{bank},
	}
	coverage := Measure(app, sample)
	assert.Equal(t, []int{0}, coverage.Conflicts)
	assert.Empty(t, coverage.ConflictViews)
	assert.Equal(t, []mapper.InstructionLocation{loc}, coverage.Sample.OperandViews)
	assert.Len(t, sample.OperandViews, 2)
	alias := *bank
	alias.BaseAddress = 0xa000
	app.PRG = append(app.PRG, &alias, &alias)
	coverage = Measure(app, sample)
	assert.Equal(t, []mapper.InstructionLocation{loc}, coverage.ConflictViews)
}

func TestOperandViewSurvivesOpcodeAtAnotherAlias(t *testing.T) {
	bank := testBank(code(0xea))
	bank.Offsets[0].Code = "nop"
	loc := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	sample := Sample{
		Views: []mapper.InstructionLocation{
			{
				ROMOffset: 0,
				Address:   0x8000,
			},
		},
		OperandViews: []mapper.InstructionLocation{loc},
	}
	app := &program.Program{
		PRG: []*program.PRGBank{bank},
	}
	before := Measure(app, sample)
	alias := *bank
	alias.BaseAddress = 0xa000
	app.PRG = append(app.PRG, &alias)
	after := Measure(app, sample)
	assert.Empty(t, after.Conflicts)
	assert.Equal(t, []mapper.InstructionLocation{loc}, after.ConflictViews)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.True(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []mapper.InstructionLocation{loc}, change.AddedConflictViews)
	removed, err := Compare(after, before)
	assert.NoError(t, err)
	assert.Equal(t, []mapper.InstructionLocation{loc}, removed.RemovedConflictViews)
	assert.False(t, removed.Regressed())
	alias.Offsets = append([]program.Offset(nil), alias.Offsets...)
	alias.Offsets[0].SetType(program.CodeAsData)
	assert.Equal(t, after.ConflictViews, Measure(app, sample).ConflictViews)
}

func TestOperandViewsKeepOverlappingCode(t *testing.T) {
	loc := mapper.InstructionLocation{
		ROMOffset: 1,
		Address:   0x8001,
	}
	sample := Sample{
		Views:        []mapper.InstructionLocation{loc},
		OperandViews: []mapper.InstructionLocation{loc, loc},
	}
	coverage := Measure(&program.Program{}, sample)
	assert.Empty(t, coverage.Sample.OperandViews)
	assert.Empty(t, coverage.Sample.Operands)
	assert.Empty(t, coverage.ConflictViews)
}

func TestCompareRequiresSameOperandViews(t *testing.T) {
	sample := Sample{
		OperandViews: []mapper.InstructionLocation{
			{
				ROMOffset: 1,
				Address:   0x8001,
			},
		},
	}
	before := Measure(&program.Program{}, sample)
	sample.OperandViews[0].Address = 0xa001
	after := Measure(&program.Program{}, sample)
	_, err := Compare(before, after)
	assert.ErrorContains(t, err, "same execution sample")
}

func TestWriteOperandViewsReturnsEvidenceAndErrors(t *testing.T) {
	loc := mapper.InstructionLocation{
		ROMOffset: 1,
		Address:   0x8001,
	}
	coverage := Coverage{
		Sample: Sample{
			OperandViews: []mapper.InstructionLocation{loc},
		},
		ConflictViews: []mapper.InstructionLocation{loc},
	}
	var out strings.Builder
	assert.NoError(t, coverage.Write(&out))
	assert.Contains(t, out.String(), "executed operand CPU views 1, conflicting code starts 1")
	assert.Contains(t, out.String(), "operand conflict CPU view ROM $000001 CPU $8001")
	assert.ErrorIs(t, coverage.writeOperandViews(&viewErrorWriter{}), io.ErrClosedPipe)
	assert.ErrorIs(t, coverage.writeOperandViews(&viewErrorWriter{
		remaining: 1,
	}), io.ErrClosedPipe)
}
