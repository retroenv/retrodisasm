package disasm

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrodisasm/internal/quality"
)

// cleanerView changes the output origin only when the new view keeps the
// decoded instructions and has no less bank evidence. This prevents a high
// quality score for a small view from removing code in the selected view.
func (pm *programMerger) cleanerView(base *program.PRGBank) *program.PRGBank {
	if base == nil || len(pm.origins[base.ID]) < 2 {
		return base
	}
	key := mapper.ViewKey{
		Bank:   base.ID,
		Origin: base.BaseAddress,
	}
	score := quality.AnalyzeBank(base, pm.app.Mapper).CleanInstructionScore()
	for _, origin := range pm.origins[base.ID] {
		next := mapper.ViewKey{
			Bank:   base.ID,
			Origin: origin,
		}
		view := pm.views[next]
		if view == nil || view == base || pm.hints[next] != pm.hints[key] || pm.known[next] < pm.known[key] ||
			!quality.PreservesDecodedBank(base, view) {

			continue
		}
		if clean := quality.AnalyzeBank(view, pm.app.Mapper).CleanInstructionScore(); clean > score {
			base = view
			key = next
			score = clean
		}
	}

	return base
}
