package quality

import (
	"math"
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestCleanInstructionScoreUsesEvidenceSize(t *testing.T) {
	small := Report{
		Instructions: 3,
	}
	large := Report{
		Instructions: 300,
	}
	suspicious := Report{
		Instructions: 300,
		Suspicious:   90,
	}
	mostlyData := Report{
		Instructions: 300,
		Suspicious:   240,
	}
	assert.True(t, large.CleanInstructionScore() > suspicious.CleanInstructionScore())
	assert.True(t, suspicious.CleanInstructionScore() > small.CleanInstructionScore())
	assert.True(t, small.CleanInstructionScore() > mostlyData.CleanInstructionScore())
	all := Report{
		Instructions: 2,
	}
	assert.True(t, math.Abs(all.CleanInstructionScore()-1.0/3.0) < 1e-12)
}

func TestCleanInstructionScoreBounds(t *testing.T) {
	for _, count := range []int{0, 1, 2, 100, 10000} {
		previous := 1.0
		for suspicious := 0; suspicious <= count; suspicious++ {
			report := Report{
				Instructions: count,
				Suspicious:   suspicious,
			}
			score := report.CleanInstructionScore()
			assert.False(t, math.IsNaN(score))
			assert.True(t, score >= 0 && score <= previous)
			previous = score
		}
	}
	assert.Equal(t, 0.0, (Report{}).CleanInstructionScore())
}

func TestAnalyzeBankPreservesOffsetsAndInput(t *testing.T) {
	bank := testBank(code(0x8d, 2, 0x20), data(0xa9, 0, 0x8d, 0, 0x20, 0xa9, 1, 0x60))
	bank.ID = 3
	bank.BaseAddress = 0xa000
	bank.ROMOffset = 0x4000
	original := slices.Clone(bank.Offsets)
	for i := range original {
		original[i].Data = slices.Clone(original[i].Data)
	}
	expected := Analyze(&program.Program{
		PRG: []*program.PRGBank{bank},
	})
	actual := AnalyzeBank(bank, 0)
	assert.True(t, len(actual.Warnings) > 0)
	assert.True(t, len(actual.MissedExamples) > 0)
	assert.Equal(t, expected, actual)
	assert.Equal(t, 0x4000, bank.ROMOffset)
	assert.Equal(t, original, bank.Offsets)
}

func TestAnalyzeBankUsesMapperRegisters(t *testing.T) {
	bank := testBank(code(0x8d, 0, 0x80))
	fixed := AnalyzeBank(bank, 0)
	banked := AnalyzeBank(bank, 4)
	assert.Equal(t, 1, fixed.Reasons[ROMWrite])
	assert.Equal(t, 0, banked.Reasons[ROMWrite])
}
