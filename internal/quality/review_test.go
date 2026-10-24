package quality

import (
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestCompareReviewsCodeOutsideSample(t *testing.T) {
	bank := testBank(code(0x60), data(0x60, 0x8d, 2, 0x20, 0x60))
	bank.Offsets[0].Code = "rts"
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	sample := Sample{
		Frames:  120,
		Opcodes: []int{0, 1},
	}
	before := Measure(app, sample)
	bank.Offsets[1] = program.Offset{
		Data: []byte{0x60},
		Code: "rts",
		Type: program.CodeOffset,
	}
	bank.Offsets[2] = program.Offset{
		Data: []byte{0x8d, 2, 0x20},
		Code: "sta $2002",
		Type: program.CodeOffset,
	}
	bank.Offsets[3].Data = nil
	bank.Offsets[4].Data = nil
	bank.Offsets[5] = program.Offset{
		Data: []byte{0x60},
		Code: "rts",
		Type: program.CodeOffset,
	}
	after := Measure(app, sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, 100.0, after.DecodedPercent())
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []int{2, 5}, change.AddedUnobserved)
	assert.Equal(t, []Warning{{ROMOffset: 2, Reason: ReadOnlyWrite}}, change.AddedWarnings)

	// A valid new function also needs review. It is not a measured error.
	bank.Offsets[2].Type = program.DataOffset
	change, err = Compare(before, Measure(app, sample))
	assert.NoError(t, err)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Empty(t, change.AddedWarnings)
}

func TestCompareReviewsWarningLocationsAndReasons(t *testing.T) {
	app := &program.Program{PRG: []*program.PRGBank{testBank(code(0x00), data(0x00))}}
	before := Measure(app, Sample{})
	app.PRG[0].Offsets[0].Type = program.DataOffset
	app.PRG[0].Offsets[1].Type = program.CodeOffset
	after := Measure(app, Sample{})
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []Warning{{ROMOffset: 1, Reason: Brk}}, change.AddedWarnings)
	assert.Equal(t, []Warning{{ROMOffset: 0, Reason: Brk}}, change.RemovedWarnings)
	assert.Equal(t, []int{1}, change.AddedUnobserved)
	assert.True(t, change.NeedsReview())

	// The reason is part of the warning identity, at the same location.
	previous := after
	after.Warnings = []Warning{{ROMOffset: 1, Reason: Decimal}}
	change, err = Compare(previous, after)
	assert.NoError(t, err)
	assert.Equal(t, []Warning{{ROMOffset: 1, Reason: Decimal}}, change.AddedWarnings)
	assert.Equal(t, []Warning{{ROMOffset: 1, Reason: Brk}}, change.RemovedWarnings)
}

func TestCompareRequiresSameMeasurementVersion(t *testing.T) {
	before := Measure(&program.Program{}, Sample{})
	assert.NotEqual(t, 0, before.Version)
	after := before
	after.Version = 0
	_, err := Compare(before, after)
	assert.ErrorContains(t, err, "same measurement version")
	_, err = Compare(after, before)
	assert.ErrorContains(t, err, "same measurement version")
	_, err = Compare(after, after)
	assert.ErrorContains(t, err, "current measurement version")
	after.Version = before.Version - 1
	_, err = Compare(after, after)
	assert.ErrorContains(t, err, "current measurement version")
	after.Version = before.Version + 1
	_, err = Compare(after, after)
	assert.ErrorContains(t, err, "current measurement version")
}

func TestWarningsKeepLocationsBeyondExamples(t *testing.T) {
	bank := program.NewPRGBank(maxExamples + 2)
	bank.BaseAddress = 0x8000
	for i := range bank.Offsets {
		bank.Offsets[i] = program.Offset{
			Data: []byte{0},
			Type: program.CodeOffset,
		}
	}
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	before := Measure(app, Sample{})
	bank.Offsets[maxExamples+1].Type = program.DataOffset
	after := Measure(app, Sample{})
	change, err := Compare(after, before)
	assert.NoError(t, err)
	assert.Equal(t, []Warning{{ROMOffset: maxExamples + 1, Reason: Brk}}, change.AddedWarnings)
	assert.Len(t, Analyze(app).Examples, maxExamples)
}

func TestWarningsUsePhysicalLocations(t *testing.T) {
	bank := testBank(code(0x00))
	bank.ROMOffset = 0x4000
	alias := *bank
	alias.BaseAddress = 0xa000
	other := *bank
	other.ROMOffset = 0x6000
	app := &program.Program{PRG: []*program.PRGBank{&other, bank, &alias}}
	report := Analyze(app)
	want := []Warning{{ROMOffset: 0x4000, Reason: Brk}, {ROMOffset: 0x6000, Reason: Brk}}
	assert.Equal(t, want, report.Warnings)
	coverage := Measure(app, Sample{})
	assert.Equal(t, want, coverage.Warnings)
	assert.Equal(t, []int{0x4000, 0x6000}, coverage.UnobservedLocations)
	assert.Len(t, coverage.UnobservedLocations, coverage.Unobserved)
}

func TestCompareReviewResolution(t *testing.T) {
	app := &program.Program{PRG: []*program.PRGBank{testBank(code(0x00), code(0x60))}}
	before := Measure(app, Sample{Opcodes: []int{1}})
	app.PRG[0].Offsets[0].Type = program.DataOffset
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []int{0}, change.RemovedUnobserved)
	assert.Equal(t, []Warning{{ROMOffset: 0, Reason: Brk}}, change.RemovedWarnings)
	change, err = Compare(before, before)
	assert.NoError(t, err)
	assert.False(t, change.NeedsReview())
	assert.True(t, (Comparison{Lost: []int{1}}).NeedsReview())
}

func TestCompareReviewsUnobservedDecodedLoss(t *testing.T) {
	bank := testBank(code(0x60), code(0xa9, 1))
	bank.Offsets[0].Code = "rts"
	bank.Offsets[1].Code = "lda #$01"
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	before := Measure(app, Sample{Opcodes: []int{0}})
	bank.Offsets[1].SetType(program.CodeAsData)
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Empty(t, change.RemovedUnobserved)
	assert.Equal(t, []int{1}, change.LostUnobservedDecoded)
	assert.Equal(t, []int{1}, before.UnobservedDecoded)
	assert.Empty(t, before.UnobservedRaw)
	assert.Empty(t, after.UnobservedDecoded)
	assert.Equal(t, []int{1}, after.UnobservedRaw)

	change, err = Compare(after, before)
	assert.NoError(t, err)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []int{1}, change.GainedUnobservedDecoded)
}

func TestMeasureSeparatesExecutedWarnings(t *testing.T) {
	bank := testBank(code(0), code(0xf8), code(0x60))
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	before := Measure(app, Sample{
		Opcodes:  []int{0},
		Operands: []int{1},
	})
	assert.Equal(t, []Warning{{ROMOffset: 0, Reason: Brk}}, before.ObservedWarnings)
	assert.Equal(t, []Warning{{ROMOffset: 1, Reason: Decimal}}, before.UnobservedWarnings)
	assert.Len(t, before.Warnings, len(before.ObservedWarnings)+len(before.UnobservedWarnings))

	bank.Offsets[0].Type = program.DataOffset
	bank.Offsets[1].Type = program.DataOffset
	after := Measure(app, before.Sample)
	change, err := Compare(after, before)
	assert.NoError(t, err)
	assert.Equal(t, before.ObservedWarnings, change.AddedObservedWarnings)
	assert.Equal(t, before.UnobservedWarnings, change.AddedUnobservedWarnings)
	assert.True(t, change.NeedsReview())
	var output strings.Builder
	assert.NoError(t, before.Write(&output))
	assert.Contains(t, output.String(), "warnings at observed starts 1, warnings at unobserved starts 1")
}

func TestAnalyzeCountsPhysicalCodeOnce(t *testing.T) {
	bank := testBank(code(0x00), code(0xa9, 1), data(0x60, 0xea))
	bank.ROMOffset = 0x4000
	alias := *bank
	alias.BaseAddress = 0xa000
	alias.ID = 1
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	alias.Offsets[1].SetType(program.CodeAsData)
	alias.Offsets[3] = program.Offset{
		Data: []byte{0x60},
		Code: "rts",
		Type: program.CodeOffset,
	}
	app := &program.Program{PRG: []*program.PRGBank{&alias, bank}}
	report := Analyze(app)
	assert.Equal(t, 3, report.Instructions)
	assert.Equal(t, 4, report.CodeBytes)
	assert.Equal(t, 1, report.DataBytes)
	assert.Equal(t, 1, report.Suspicious)
	assert.Equal(t, 1, report.Reasons[Brk])
	assert.Equal(t, 0, report.Reasons[CodeAsData])
	assert.Len(t, report.Examples, 1)
	assert.Equal(t, 0, report.Examples[0].Bank)
	assert.Equal(t, uint16(0x8000), report.Examples[0].Address)
}

func TestAnalyzeAliasCanResolveTarget(t *testing.T) {
	bank := testBank(code(0x4c, 3, 0x80), data(0x60))
	alias := *bank
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	alias.Offsets[3] = program.Offset{
		Data: []byte{0x60},
		Code: "rts",
		Type: program.CodeOffset,
	}
	for _, banks := range [][]*program.PRGBank{{bank, &alias}, {&alias, bank}} {
		report := Analyze(&program.Program{PRG: banks})
		assert.Equal(t, 0, report.Reasons[BadTarget])
		assert.Equal(t, 2, report.Instructions)
	}
}

func TestAnalyzeCountsOverlappingPhysicalBytesOnce(t *testing.T) {
	bank := testBank(code(0xa9, 0xea), data(0x60))
	bank.Offsets[1] = program.Offset{
		Data: []byte{0xea},
		Code: "nop",
		Type: program.CodeOffset,
	}
	report := Analyze(&program.Program{PRG: []*program.PRGBank{bank}})
	assert.Equal(t, 2, report.Instructions)
	assert.Equal(t, 2, report.CodeBytes)
	assert.Equal(t, 1, report.DataBytes)
	assert.Equal(t, 0, report.Suspicious)
}

func TestAnalyzeMissedCodeUsesPhysicalLocations(t *testing.T) {
	encoded := []byte{0xa9, 1, 0x8d, 0, 0x20, 0xa2, 0, 0x60}
	bank := testBank(data(encoded...))
	bank.ROMOffset = 0x4000
	alias := *bank
	alias.ID = 1
	alias.BaseAddress = 0xa000
	other := *bank
	other.ROMOffset = 0x6000
	for _, banks := range [][]*program.PRGBank{{&alias, bank, &other}, {&other, bank, &alias}} {
		report := Analyze(&program.Program{PRG: banks})
		assert.Equal(t, 2, report.MissedCodeRuns)
		assert.Equal(t, 16, report.MissedCodeBytes)
		assert.Equal(t, 16, report.DataBytes)
		assert.Len(t, report.MissedExamples, 2)
		assert.Equal(t, uint16(0x8000), report.MissedExamples[0].Address)
	}

	// Code in one output view must not also count as missed code.
	codeView := testBank(code(0xa9, 1), code(0x8d, 0, 0x20), code(0xa2, 0), code(0x60))
	codeView.ROMOffset = bank.ROMOffset
	report := Analyze(&program.Program{PRG: []*program.PRGBank{bank, codeView}})
	assert.Equal(t, 0, report.MissedCodeRuns)
	assert.Equal(t, 0, report.MissedCodeBytes)
	assert.Equal(t, 8, report.CodeBytes)
	assert.Equal(t, 0, report.DataBytes)
}
