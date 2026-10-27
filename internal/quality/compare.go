package quality

import (
	"cmp"
	"errors"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
)

// Comparison records location changes. A net gain cannot hide a lost
// instruction, a new missing location, or a new operand conflict.
type Comparison struct {
	Gained           []int
	Lost             []int
	AddedMissing     []int
	AddedConflicts   []int
	RemovedConflicts []int

	// Raw overlap changes require review. These starts remain raw code.
	AddedRawOverlaps   []int
	RemovedRawOverlaps []int

	// Changes to traced starts outside the sample need review. They do not
	// prove an error.
	AddedUnobserved         []int
	RemovedUnobserved       []int
	GainedUnobservedDecoded []int
	LostUnobservedDecoded   []int

	// Warning changes need review. They do not prove an error.
	AddedWarnings           []Warning
	RemovedWarnings         []Warning
	AddedObservedWarnings   []Warning
	AddedUnobservedWarnings []Warning

	// These physical gains and losses have decoded output only at CPU
	// addresses that do not match the supplied execution views. They remain
	// in Gained and Lost. Losses still make Regressed return true.
	GainedUnmatchedDecoded []int
	LostUnmatchedDecoded   []int

	// View changes require review even if a different CPU origin keeps the
	// same physical start decoded. They do not prove a sampled regression.
	AddedCodeViews   []CodeView
	RemovedCodeViews []CodeView

	// These changes use the CPU addresses in Views and OperandViews.
	GainedDecodedViews   []mapper.InstructionLocation
	LostDecodedViews     []mapper.InstructionLocation
	AddedMissingViews    []mapper.InstructionLocation
	AddedConflictViews   []mapper.InstructionLocation
	RemovedConflictViews []mapper.InstructionLocation

	// LossDetails describes the output at newly lost locations when the
	// after measurement includes OutputIssues. Older reports can omit it.
	LossDetails []OutputIssue
}

// Regressed reports any loss of decoded or traced coverage, or a new conflict.
func (c Comparison) Regressed() bool {
	return len(c.Lost) != 0 || len(c.AddedMissing) != 0 || len(c.AddedConflicts) != 0 ||
		len(c.LostDecodedViews) != 0 || len(c.AddedMissingViews) != 0 || len(c.AddedConflictViews) != 0
}

// NeedsReview reports measured regressions, new warnings, changes in code
// outside the sample, raw overlaps, and output view changes. These changes
// do not prove an error.
func (c Comparison) NeedsReview() bool {
	return c.Regressed() || len(c.AddedWarnings) != 0 || len(c.AddedUnobserved) != 0 ||
		len(c.RemovedUnobserved) != 0 || len(c.LostUnobservedDecoded) != 0 || len(c.GainedUnobservedDecoded) != 0 ||
		len(c.AddedCodeViews) != 0 || len(c.RemovedCodeViews) != 0 ||
		len(c.AddedRawOverlaps) != 0 || len(c.RemovedRawOverlaps) != 0
}

// Compare requires the current measurement version and the same PRG size,
// checksum, execution sample, and hint mode.
func Compare(before, after Coverage) (Comparison, error) {
	if before.Version != after.Version {
		return Comparison{}, errors.New("quality comparison requires the same measurement version")
	}
	if before.Version != measurementVersion {
		return Comparison{}, errors.New("quality comparison requires the current measurement version")
	}
	if before.ROMSize != after.ROMSize || before.PRGChecksum != after.PRGChecksum {
		return Comparison{}, errors.New("quality comparison requires the same PRG ROM")
	}
	if before.Hinted != after.Hinted {
		return Comparison{}, errors.New("quality comparison requires the same execution hint mode")
	}
	first := normalizeSample(before.Sample)
	second := normalizeSample(after.Sample)
	if first.Frames != second.Frames || !slices.Equal(first.Opcodes, second.Opcodes) ||
		!slices.Equal(first.Operands, second.Operands) || !slices.Equal(first.Views, second.Views) ||
		!slices.Equal(first.OperandViews, second.OperandViews) {

		return Comparison{}, errors.New("quality comparison requires the same execution sample")
	}
	change := Comparison{
		Gained:           difference(after.Decoded, before.Decoded),
		Lost:             difference(before.Decoded, after.Decoded),
		AddedMissing:     difference(after.Missing, before.Missing),
		AddedConflicts:   difference(after.Conflicts, before.Conflicts),
		RemovedConflicts: difference(before.Conflicts, after.Conflicts),

		AddedRawOverlaps:   difference(after.RawOverlaps, before.RawOverlaps),
		RemovedRawOverlaps: difference(before.RawOverlaps, after.RawOverlaps),

		AddedUnobserved:         difference(after.UnobservedLocations, before.UnobservedLocations),
		RemovedUnobserved:       difference(before.UnobservedLocations, after.UnobservedLocations),
		GainedUnobservedDecoded: difference(after.UnobservedDecoded, before.UnobservedDecoded),
		LostUnobservedDecoded:   difference(before.UnobservedDecoded, after.UnobservedDecoded),

		AddedWarnings:           warningDifference(after.Warnings, before.Warnings),
		RemovedWarnings:         warningDifference(before.Warnings, after.Warnings),
		AddedObservedWarnings:   warningDifference(after.ObservedWarnings, before.ObservedWarnings),
		AddedUnobservedWarnings: warningDifference(after.UnobservedWarnings, before.UnobservedWarnings),

		AddedCodeViews:   codeViewDifference(after.CodeViews, before.CodeViews),
		RemovedCodeViews: codeViewDifference(before.CodeViews, after.CodeViews),

		GainedDecodedViews:   instructionLocationDifference(after.DecodedViews, before.DecodedViews),
		LostDecodedViews:     instructionLocationDifference(before.DecodedViews, after.DecodedViews),
		AddedMissingViews:    instructionLocationDifference(after.MissingViews, before.MissingViews),
		AddedConflictViews:   instructionLocationDifference(after.ConflictViews, before.ConflictViews),
		RemovedConflictViews: instructionLocationDifference(before.ConflictViews, after.ConflictViews),
	}
	change.GainedUnmatchedDecoded = unmatchedDecoded(after, change.Gained)
	change.LostUnmatchedDecoded = unmatchedDecoded(before, change.Lost)
	change.LossDetails = lossOutputDetails(after.OutputIssues, change)

	return change, nil
}

func warningDifference(first, second []Warning) []Warning {
	return setDifference(first, second, compareWarnings)
}

func sortedWarnings(warnings []Warning) []Warning {
	return sortedSet(warnings, compareWarnings)
}

func compareWarnings(first, second Warning) int {
	return cmp.Or(cmp.Compare(first.ROMOffset, second.ROMOffset), cmp.Compare(first.Reason, second.Reason))
}

func difference(first, second []int) []int {
	return setDifference(first, second, cmp.Compare[int])
}

// sortedSet returns a sorted copy of values with no duplicates. The compare
// function must return zero only for equal values. The input does not change.
func sortedSet[T comparable](values []T, compare func(T, T) int) []T {
	values = slices.Clone(values)
	slices.SortFunc(values, compare)
	return slices.Compact(values)
}

// setDifference returns the sorted values of first that are not in second,
// with no duplicates. The inputs do not change.
func setDifference[T comparable](first, second []T, compare func(T, T) int) []T {
	second = sortedSet(second, compare)
	var result []T
	for _, value := range sortedSet(first, compare) {
		if _, found := slices.BinarySearchFunc(second, value, compare); !found {
			result = append(result, value)
		}
	}

	return result
}

// compareBool orders false before true.
func compareBool(first, second bool) int {
	switch {
	case first == second:
		return 0
	case first:
		return 1
	default:
		return -1
	}
}
