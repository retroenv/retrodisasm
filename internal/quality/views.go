package quality

import "cmp"

// CodeView identifies a traced start at one CPU address. Decoded is false
// when the output writes this instruction as raw bytes. Duplicate output
// views have one entry. Bank IDs and label names do not affect identity.
type CodeView struct {
	ROMOffset int
	Address   uint16
	Decoded   bool
}

func codeViewDifference(first, second []CodeView) []CodeView {
	return setDifference(first, second, compareCodeViews)
}

func compareCodeViews(first, second CodeView) int {
	return cmp.Or(cmp.Compare(first.ROMOffset, second.ROMOffset), cmp.Compare(first.Address, second.Address),
		compareBool(first.Decoded, second.Decoded))
}
