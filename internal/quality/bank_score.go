package quality

import (
	"math"

	"github.com/retroenv/retrodisasm/internal/program"
)

const cleanScoreDeviations = 2

// CleanInstructionScore returns the lower score bound for the fraction of
// instructions with no warning. Small instruction counts have lower scores.
// The score is a heuristic signal and does not prove that bytes are code.
func (r Report) CleanInstructionScore() float64 {
	if r.Instructions <= 0 {
		return 0
	}
	count := float64(r.Instructions)
	suspicious := min(max(r.Suspicious, 0), r.Instructions)
	fraction := float64(r.Instructions-suspicious) / count
	squared := float64(cleanScoreDeviations * cleanScoreDeviations)
	center := fraction + squared/(2*count)
	spread := cleanScoreDeviations * math.Sqrt((fraction*(1-fraction)+squared/(4*count))/count)

	return max(0, (center-spread)/(1+squared/count))
}

// AnalyzeBank returns the quality signals for one bank. Its work is bounded
// by the bank size. Report locations keep their physical ROM offsets.
func AnalyzeBank(bank *program.PRGBank, mapperID uint16) Report {
	local := *bank
	local.ROMOffset = 0
	report := Analyze(&program.Program{
		PRG:    []*program.PRGBank{&local},
		Mapper: mapperID,
	})
	for i := range report.Examples {
		report.Examples[i].ROMOffset += bank.ROMOffset
	}

	for i := range report.Warnings {
		report.Warnings[i].ROMOffset += bank.ROMOffset
	}

	for i := range report.MissedExamples {
		report.MissedExamples[i].ROMOffset += bank.ROMOffset
	}

	return report
}
