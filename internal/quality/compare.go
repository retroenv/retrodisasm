package quality

import (
	"errors"
	"slices"
)

// Comparison records location changes. A net gain cannot hide a lost
// instruction, a new missing location, or a new operand conflict.
type Comparison struct {
	Gained           []int
	Lost             []int
	AddedMissing     []int
	AddedConflicts   []int
	RemovedConflicts []int
}

// Regressed reports any loss of decoded or traced coverage, or a new conflict.
func (c Comparison) Regressed() bool {
	return len(c.Lost) != 0 || len(c.AddedMissing) != 0 || len(c.AddedConflicts) != 0
}

// Compare requires the same PRG size, checksum, execution sample, and hint mode.
func Compare(before, after Coverage) (Comparison, error) {
	if before.ROMSize != after.ROMSize || before.PRGChecksum != after.PRGChecksum {
		return Comparison{}, errors.New("quality comparison requires the same PRG ROM")
	}
	if before.Hinted != after.Hinted {
		return Comparison{}, errors.New("quality comparison requires the same execution hint mode")
	}
	first, second := normalizeSample(before.Sample), normalizeSample(after.Sample)
	if first.Frames != second.Frames || !slices.Equal(first.Opcodes, second.Opcodes) ||
		!slices.Equal(first.Operands, second.Operands) {

		return Comparison{}, errors.New("quality comparison requires the same execution sample")
	}
	return Comparison{
		Gained:           difference(after.Decoded, before.Decoded),
		Lost:             difference(before.Decoded, after.Decoded),
		AddedMissing:     difference(after.Missing, before.Missing),
		AddedConflicts:   difference(after.Conflicts, before.Conflicts),
		RemovedConflicts: difference(before.Conflicts, after.Conflicts),
	}, nil
}

func difference(first, second []int) []int {
	second = sortedUnique(second)
	var result []int
	for _, value := range sortedUnique(first) {
		if _, found := slices.BinarySearch(second, value); !found {
			result = append(result, value)
		}
	}
	return result
}
