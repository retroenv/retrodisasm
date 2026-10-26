package quality

import (
	"io"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

type viewErrorWriter struct {
	remaining int
}

func (w *viewErrorWriter) Write(p []byte) (int, error) {
	if w.remaining == 0 {
		return 0, io.ErrClosedPipe
	}
	w.remaining--
	return len(p), nil
}

func TestMeasureRequiresExecutedCPUAddress(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	view := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank}}, Sample{
		Views: []mapper.InstructionLocation{view, view},
	})
	assert.Equal(t, []int{0}, coverage.Decoded)
	assert.Equal(t, 100.0, coverage.DecodedPercent())
	assert.Empty(t, coverage.DecodedViews)
	assert.Equal(t, []mapper.InstructionLocation{view}, coverage.MissingViews)
	assert.Equal(t, []mapper.InstructionLocation{view}, coverage.Sample.Views)
	var out strings.Builder
	assert.NoError(t, coverage.Write(&out))
	assert.Contains(t, out.String(), "executed CPU views 1, decoded 0, raw 0, missing 1")
	assert.Contains(t, out.String(), "missing CPU view ROM $000000 CPU $A000")
}

func TestMeasureKeepsRawExecutedView(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	alias := *bank
	alias.BaseAddress = 0xa000
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	alias.Offsets[0].SetType(program.CodeAsData)
	view := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	app := &program.Program{PRG: []*program.PRGBank{bank, &alias, &alias}}
	sample := Sample{Views: []mapper.InstructionLocation{view}}
	coverage := Measure(app, sample)
	assert.Equal(t, []int{0}, coverage.Decoded)
	assert.Empty(t, coverage.DecodedViews)
	assert.Equal(t, []mapper.InstructionLocation{view}, coverage.RawViews)
	assert.Empty(t, coverage.MissingViews)
	var out strings.Builder
	assert.NoError(t, coverage.Write(&out))
	assert.Contains(t, out.String(), "raw CPU view ROM $000000 CPU $A000")
	decoded := *bank
	decoded.BaseAddress = 0xa000
	app.PRG = append(app.PRG, &decoded)
	coverage = Measure(app, sample)
	assert.Equal(t, []mapper.InstructionLocation{view}, coverage.DecodedViews)
	assert.Empty(t, coverage.RawViews)
}

func TestCompareDetectsExecutedViewLoss(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	alias := *bank
	alias.BaseAddress = 0xa000
	view := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	app := &program.Program{PRG: []*program.PRGBank{bank, &alias}}
	before := Measure(app, Sample{Views: []mapper.InstructionLocation{view}})
	app.PRG = app.PRG[:1]
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, before.Decoded, after.Decoded)
	assert.Empty(t, change.Lost)
	assert.Equal(t, []mapper.InstructionLocation{view}, change.LostDecodedViews)
	assert.Equal(t, []mapper.InstructionLocation{view}, change.AddedMissingViews)
	assert.True(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	change, err = Compare(after, before)
	assert.NoError(t, err)
	assert.Equal(t, []mapper.InstructionLocation{view}, change.GainedDecodedViews)
	assert.False(t, change.Regressed())
}

func TestCompareDetectsRawExecutedViewLoss(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	alias := *bank
	alias.BaseAddress = 0xa000
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	view := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	app := &program.Program{PRG: []*program.PRGBank{bank, &alias}}
	before := Measure(app, Sample{Views: []mapper.InstructionLocation{view}})
	alias.Offsets[0].SetType(program.CodeAsData)
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []mapper.InstructionLocation{view}, change.LostDecodedViews)
	assert.Empty(t, change.AddedMissingViews)
	assert.True(t, change.Regressed())
	app.PRG = app.PRG[:1]
	missing := Measure(app, before.Sample)
	change, err = Compare(after, missing)
	assert.NoError(t, err)
	assert.Empty(t, change.LostDecodedViews)
	assert.Equal(t, []mapper.InstructionLocation{view}, change.AddedMissingViews)
	assert.True(t, change.Regressed())
}

func TestCompareRequiresSameExecutedViews(t *testing.T) {
	first := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0x8000,
	}
	second := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	views := []mapper.InstructionLocation{second, first, second}
	before := Measure(&program.Program{}, Sample{Views: views})
	after := Measure(&program.Program{}, Sample{Views: []mapper.InstructionLocation{first, second}})
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.False(t, change.NeedsReview())
	assert.Equal(t, []mapper.InstructionLocation{second, first, second}, views)
	after = Measure(&program.Program{}, Sample{
		Opcodes: []int{0},
		Views:   []mapper.InstructionLocation{first},
	})
	_, err = Compare(before, after)
	assert.ErrorContains(t, err, "same execution sample")
	after = Measure(&program.Program{}, Sample{Opcodes: []int{0}})
	_, err = Compare(before, after)
	assert.ErrorContains(t, err, "same execution sample")
}

func TestExecutedViewsPreservePhysicalBanks(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	first := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0x8000,
	}
	second := mapper.InstructionLocation{
		ROMOffset: 0x4000,
		Address:   0x8000,
	}
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank}}, Sample{
		Views:    []mapper.InstructionLocation{second, first},
		Operands: []int{0, 0x4000},
	})
	assert.Equal(t, []mapper.InstructionLocation{first}, coverage.DecodedViews)
	assert.Equal(t, []mapper.InstructionLocation{second}, coverage.MissingViews)
	assert.Equal(t, []int{0, 0x4000}, coverage.Sample.Opcodes)
	assert.Empty(t, coverage.Sample.Operands)
	assert.Empty(t, Measure(&program.Program{}, Sample{}).MissingViews)
}

func TestWriteExecutedViewsReturnsErrors(t *testing.T) {
	loc := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0x8000,
	}
	coverage := Coverage{
		Sample:       Sample{Views: []mapper.InstructionLocation{loc}},
		RawViews:     []mapper.InstructionLocation{loc},
		MissingViews: []mapper.InstructionLocation{loc},
	}
	for remaining := range 3 {
		assert.ErrorIs(t, coverage.writeViews(&viewErrorWriter{remaining: remaining}), io.ErrClosedPipe)
	}
	assert.ErrorIs(t, (Coverage{}).writeViews(&viewErrorWriter{}), io.ErrClosedPipe)
}
