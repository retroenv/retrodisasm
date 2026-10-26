package quality

import (
	"slices"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestCompareIdentifiesLossOfUnmatchedPhysicalDecode(t *testing.T) {
	bank := decodedTestBank(code(0x60))
	app := &program.Program{
		PRG: []*program.PRGBank{bank},
	}
	sample := Sample{
		Views: []mapper.InstructionLocation{
			{
				ROMOffset: 0,
				Address:   0xa000,
			},
		},
	}
	before := Measure(app, sample)
	bank.Offsets[0].Type = program.DataOffset
	bank.Offsets[0].Code = ""
	after := Measure(app, sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []int{0}, before.UnmatchedDecoded())
	assert.Equal(t, []int{0}, change.Lost)
	assert.Equal(t, []int{0}, change.LostUnmatchedDecoded)
	assert.Empty(t, change.LostDecodedViews)
	assert.True(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	change, err = Compare(after, before)
	assert.NoError(t, err)
	assert.Equal(t, []int{0}, change.Gained)
	assert.Equal(t, []int{0}, change.GainedUnmatchedDecoded)
	assert.Empty(t, change.GainedDecodedViews)
	var out strings.Builder
	assert.NoError(t, before.Write(&out))
	assert.Contains(t, out.String(), "physical decoded without a matching sampled CPU view 1")
}

func TestUnmatchedDecodedRequiresSampleAndOutputEvidence(t *testing.T) {
	bank := decodedTestBank(code(0xea), code(0xea), code(0x60))
	alias := *bank
	alias.BaseAddress = 0xa000
	alias.Offsets = slices.Clone(bank.Offsets)
	alias.Offsets[0].SetType(program.CodeAsData)
	sample := Sample{
		Opcodes: []int{0, 1, 2},
		Views: []mapper.InstructionLocation{
			{
				ROMOffset: 0,
				Address:   0xa000,
			},
			{
				ROMOffset: 1,
				Address:   0xa001,
			},
			{
				ROMOffset: 1,
				Address:   0xc001,
			},
		},
	}
	coverage := Measure(&program.Program{
		PRG: []*program.PRGBank{bank, &alias},
	}, sample)
	assert.Equal(t, []int{0}, coverage.UnmatchedDecoded())
	coverage.Decoded = []int{2, 0, 0, 1}
	original := slices.Clone(coverage.Decoded)
	assert.Equal(t, []int{0}, coverage.UnmatchedDecoded())
	assert.Equal(t, original, coverage.Decoded)
	coverage.Sample.Views = nil
	assert.Empty(t, coverage.UnmatchedDecoded())
	coverage.Sample = sample
	coverage.CodeViews = nil
	assert.Empty(t, coverage.UnmatchedDecoded())
}

func TestCompareKeepsMatchedLossSeparateFromUnmatchedLoss(t *testing.T) {
	bank := decodedTestBank(code(0x60))
	sample := Sample{
		Views: []mapper.InstructionLocation{
			{
				ROMOffset: 0,
				Address:   0x8000,
			},
		},
	}
	app := &program.Program{
		PRG: []*program.PRGBank{bank},
	}
	before := Measure(app, sample)
	bank.Offsets[0].SetType(program.CodeAsData)
	after := Measure(app, sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []int{0}, change.Lost)
	assert.Equal(t, sample.Views, change.LostDecodedViews)
	assert.Empty(t, change.LostUnmatchedDecoded)
	assert.True(t, change.Regressed())
}
