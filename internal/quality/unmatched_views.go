package quality

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/set"
)

// UnmatchedDecoded returns physical decoded starts with no decoded output
// at any CPU address that the sample supplies for that location. Locations
// without sampled CPU addresses or output views are excluded. The result
// does not prove that unobserved CPU origins are incorrect.
func (c Coverage) UnmatchedDecoded() []int {
	return unmatchedDecoded(c, c.Decoded)
}

func unmatchedDecoded(c Coverage, locations []int) []int {
	if len(c.Sample.Views) == 0 || len(locations) == 0 {
		return nil
	}
	views := set.NewFromSlice(c.Sample.Views)
	sampled := set.New[int]()
	for _, loc := range c.Sample.Views {
		sampled.Add(loc.ROMOffset)
	}

	matched := set.New[int]()
	unmatched := set.New[int]()
	for _, view := range c.CodeViews {
		if !view.Decoded || !sampled.Contains(view.ROMOffset) {
			continue
		}
		loc := mapper.InstructionLocation{
			ROMOffset: view.ROMOffset,
			Address:   view.Address,
		}
		if views.Contains(loc) {
			matched.Add(loc.ROMOffset)
		} else {
			unmatched.Add(loc.ROMOffset)
		}
	}

	var result []int
	for _, physical := range sortedUnique(locations) {
		if unmatched.Contains(physical) && !matched.Contains(physical) {
			result = append(result, physical)
		}
	}

	return result
}
