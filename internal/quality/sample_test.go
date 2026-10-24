package quality

import (
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestMeasurePhysicalCoverage(t *testing.T) {
	first := program.NewPRGBank(8)
	first.BaseAddress = 0x8000
	first.Offsets[0] = program.Offset{
		Data: []byte{0xa9, 1},
		Code: "lda #$01",
		Type: program.CodeOffset,
	}
	first.Offsets[1].Type = program.CodeOffset
	first.Offsets[2] = program.Offset{
		Data: []byte{0xa9, 2},
		Type: program.CodeAsData,
	}
	first.Offsets[4] = program.Offset{
		Data: []byte{0xea},
		Type: program.DataOffset,
	}
	first.Offsets[6] = program.Offset{
		Data: []byte{0x60},
		Code: "rts",
		Type: program.CodeOffset,
	}
	second := program.NewPRGBank(8)
	second.ROMOffset = 16
	second.BaseAddress = 0x8000
	second.Offsets[0] = program.Offset{
		Data: []byte{0x60},
		Code: "rts",
		Type: program.CodeOffset,
	}
	alias := *first
	alias.BaseAddress = 0xa000
	app := &program.Program{PRG: []*program.PRGBank{first, second, &alias}}
	sample := Sample{
		Frames:   120,
		Opcodes:  []int{16, 0, 2, 4, 0},
		Operands: []int{0, 1, 2, 3, 6, 6},
	}
	coverage := Measure(app, sample)
	assert.Equal(t, []int{0, 16}, coverage.Decoded)
	assert.Equal(t, []int{2}, coverage.Raw)
	assert.Equal(t, []int{4}, coverage.Missing)
	assert.Equal(t, []int{6}, coverage.Conflicts)
	assert.Equal(t, 1, coverage.Unobserved)
	assert.Equal(t, 50.0, coverage.DecodedPercent())
	assert.Equal(t, 24, coverage.ROMSize)
	assert.Equal(t, []int{16, 0, 2, 4, 0}, sample.Opcodes)
	assert.Equal(t, []int{0, 1, 2, 3, 6, 6}, sample.Operands)
}

func TestMeasureOverlappingCode(t *testing.T) {
	bank := program.NewPRGBank(2)
	bank.Offsets[0] = program.Offset{
		Data: []byte{0xa9, 0xea},
		Code: "lda #$EA",
		Type: program.CodeOffset,
	}
	bank.Offsets[1] = program.Offset{
		Data: []byte{0xea},
		Code: "nop",
		Type: program.CodeOffset,
	}
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank}}, Sample{
		Opcodes:  []int{0, 1},
		Operands: []int{1},
	})
	assert.Len(t, coverage.Decoded, 2)
	assert.Len(t, coverage.Conflicts, 0)
	assert.Equal(t, 0.0, (Coverage{}).DecodedPercent())
}

func TestMeasureRawOverlap(t *testing.T) {
	bank := testBank(code(0xa9), code(0x98), code(0x60))
	bank.ROMOffset = 0x4000
	bank.Offsets[0].SetType(program.CodeAsData)
	bank.Offsets[1].Code = "tya"
	bank.Offsets[2].Code = "rts"
	sample := Sample{Opcodes: []int{0x4000, 0x4001, 0x4002}}
	app := &program.Program{PRG: []*program.PRGBank{bank, bank}}
	coverage := Measure(app, sample)
	assert.Equal(t, []int{0x4000}, coverage.Raw)
	assert.Equal(t, []int{0x4000}, coverage.RawOverlaps)
	assert.Equal(t, []int{0x4001, 0x4002}, coverage.Decoded)
	assert.Empty(t, coverage.Missing)
	assert.Empty(t, coverage.Conflicts)
	assert.Equal(t, 200.0/3, coverage.DecodedPercent())
	var out strings.Builder
	assert.NoError(t, coverage.Write(&out))
	assert.Contains(t, out.String(), "raw 1 (overlap 1)")
	assert.Contains(t, out.String(), "overlapping raw code ROM $004000")

	// A traced child alone does not prove that the code overlaps.
	sample.Opcodes = []int{0x4000, 0x4002}
	assert.Empty(t, Measure(app, sample).RawOverlaps)
	// A decoded alias takes priority over a raw representation.
	alias := *bank
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	alias.Offsets[0] = program.Offset{
		Data: []byte{0xa9, 0x98},
		Code: "lda #$98",
		Type: program.CodeOffset,
	}
	app.PRG = append(app.PRG, &alias)
	assert.Empty(t, Measure(app, sample).RawOverlaps)
}

func TestRawOverlapRequiresOneMappingWindow(t *testing.T) {
	bank := program.NewPRGBank(0x2001)
	bank.BaseAddress = 0x8000
	bank.Offsets[0x1fff] = program.Offset{
		Data: []byte{0xa9},
		Type: program.CodeAsData,
	}
	bank.Offsets[0x2000] = program.Offset{
		Data: []byte{0x98},
		Code: "tya",
		Type: program.CodeOffset,
	}
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank}}, Sample{Opcodes: []int{0x1fff, 0x2000}})
	assert.Equal(t, []int{0x1fff}, coverage.Raw)
	assert.Empty(t, coverage.RawOverlaps)
}

func TestCompareRejectsHiddenRegressions(t *testing.T) {
	before := Coverage{
		Version: measurementVersion,
		ROMSize: 8,
		Sample: Sample{
			Frames:   120,
			Opcodes:  []int{0, 2, 4},
			Operands: []int{1, 3},
		},
		Decoded:   []int{0},
		Raw:       []int{2},
		Missing:   []int{4},
		Conflicts: []int{1},
	}
	after := before
	after.Decoded = []int{2, 4}
	after.Raw = nil
	after.Missing = []int{0}
	after.Conflicts = []int{3}
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []int{2, 4}, change.Gained)
	assert.Equal(t, []int{0}, change.Lost)
	assert.Equal(t, []int{0}, change.AddedMissing)
	assert.Equal(t, []int{3}, change.AddedConflicts)
	assert.Equal(t, []int{1}, change.RemovedConflicts)
	assert.True(t, change.Regressed())
	after.Decoded = []int{0, 2, 4}
	after.Missing = nil
	after.Conflicts = nil
	change, err = Compare(before, after)
	assert.NoError(t, err)
	assert.False(t, change.Regressed())
	after.Decoded = []int{0}
	after.Missing = []int{2, 4}
	change, err = Compare(before, after)
	assert.NoError(t, err)
	assert.True(t, change.Regressed())
	assert.Equal(t, []int{2}, change.AddedMissing)
}

func TestCompareRequiresSameROMAndSample(t *testing.T) {
	before := Coverage{
		Version: measurementVersion,
		ROMSize: 4,
		Sample: Sample{
			Frames:   120,
			Opcodes:  []int{0},
			Operands: []int{1},
		},
	}
	for _, change := range []func(*Coverage){
		func(c *Coverage) { c.ROMSize++ },
		func(c *Coverage) { c.PRGChecksum++ },
		func(c *Coverage) { c.Sample.Frames++ },
		func(c *Coverage) { c.Sample.Opcodes = []int{2} },
		func(c *Coverage) { c.Sample.Operands = []int{3} },
	} {
		after := before
		change(&after)
		_, err := Compare(before, after)
		assert.Error(t, err)
	}
}

func TestCoverageWrite(t *testing.T) {
	coverage := Coverage{
		Sample: Sample{
			Frames:  120,
			Opcodes: []int{0, 2},
		},
		Decoded:   []int{0},
		Missing:   []int{2},
		Conflicts: []int{0x4002},
		Hinted:    true,
	}
	var out strings.Builder
	assert.NoError(t, coverage.Write(&out))
	assert.Contains(t, out.String(), "hinted output")
	assert.Contains(t, out.String(), "decoded 1 (50.00%)")
	assert.Contains(t, out.String(), "missing ROM $000002")
	assert.Contains(t, out.String(), "operand conflict ROM $004002")
	assert.Contains(t, out.String(), "output code views 0 (physical samples do not confirm CPU origins)")
	assert.Contains(t, out.String(), "quality: evidence: unobserved decoded 0, unobserved raw 0, "+
		"warnings at observed starts 0, warnings at unobserved starts 0")
}

func TestCompareRequiresSameHintMode(t *testing.T) {
	before := Coverage{
		Version: measurementVersion,
		ROMSize: 4,
		Sample: Sample{
			Opcodes: []int{0},
		},
		Missing: []int{0},
	}
	after := before
	after.Hinted = true
	after.Missing = nil
	after.Decoded = []int{0}
	_, err := Compare(before, after)
	assert.ErrorContains(t, err, "same execution hint mode")
	_, err = Compare(after, before)
	assert.ErrorContains(t, err, "same execution hint mode")
}
