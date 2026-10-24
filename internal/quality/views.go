package quality

import (
	"cmp"
	"slices"
)

// CodeView identifies a traced start at one CPU address. Decoded is false
// when the output writes this instruction as raw bytes. Duplicate output
// views have one entry. Bank IDs and label names do not affect identity.
type CodeView struct {
	ROMOffset int
	Address   uint16
	Decoded   bool
}

func codeViewDifference(first, second []CodeView) []CodeView {
	second = sortedCodeViews(second)
	var result []CodeView
	for _, view := range sortedCodeViews(first) {
		if _, found := slices.BinarySearchFunc(second, view, compareCodeViews); !found {
			result = append(result, view)
		}
	}

	return result
}

func sortedCodeViews(views []CodeView) []CodeView {
	views = slices.Clone(views)
	slices.SortFunc(views, compareCodeViews)
	return slices.Compact(views)
}

func compareCodeViews(first, second CodeView) int {
	if order := cmp.Or(cmp.Compare(first.ROMOffset, second.ROMOffset), cmp.Compare(first.Address, second.Address)); order != 0 {
		return order
	}
	switch {
	case first.Decoded == second.Decoded:
		return 0
	case first.Decoded:
		return 1
	default:
		return -1
	}
}
