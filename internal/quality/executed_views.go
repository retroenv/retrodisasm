package quality

import (
	"fmt"
	"io"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
)

func (c Coverage) writeViews(w io.Writer) error {
	if len(c.Sample.Views) == 0 {
		if _, err := fmt.Fprintf(w, "quality: output code views %d (physical samples do not confirm CPU origins)\n",
			len(c.CodeViews)); err != nil {
			return fmt.Errorf("writing output view count: %w", err)
		}
		return nil
	}
	if _, err := fmt.Fprintf(w, "quality: executed CPU views %d, decoded %d, raw %d, missing %d; "+
		"output code views %d; physical decoded without a matching sampled CPU view %d\n",
		len(c.Sample.Views), len(c.DecodedViews), len(c.RawViews), len(c.MissingViews), len(c.CodeViews),
		len(c.UnmatchedDecoded())); err != nil {
		return fmt.Errorf("writing executed CPU views: %w", err)
	}
	for _, group := range []struct {
		name  string
		views []mapper.InstructionLocation
	}{
		{name: "raw CPU view", views: c.RawViews},
		{name: "missing CPU view", views: c.MissingViews},
	} {
		for _, loc := range group.views[:min(len(group.views), maxExamples)] {
			if _, err := fmt.Fprintf(w, "quality:   %s ROM $%06X CPU $%04X\n", group.name, loc.ROMOffset, loc.Address); err != nil {
				return fmt.Errorf("writing executed CPU views: %w", err)
			}
		}
	}

	return nil
}

func measureExecutedViews(c *Coverage) {
	if len(c.Sample.Views) == 0 && len(c.Sample.OperandViews) == 0 {
		return
	}
	starts := make(map[mapper.InstructionLocation]codeKind)
	for _, view := range c.CodeViews {
		loc := mapper.InstructionLocation{
			ROMOffset: view.ROMOffset,
			Address:   view.Address,
		}
		kind := rawStart
		if view.Decoded {
			kind = decodedStart
		}

		if previous, found := starts[loc]; !found || kind > previous {
			starts[loc] = kind
		}
	}

	for _, loc := range c.Sample.Views {
		kind, found := starts[loc]
		switch {
		case kind == decodedStart:
			c.DecodedViews = append(c.DecodedViews, loc)
		case found:
			c.RawViews = append(c.RawViews, loc)
		default:
			c.MissingViews = append(c.MissingViews, loc)
		}
	}

	for _, loc := range c.Sample.OperandViews {
		if _, found := starts[loc]; found {
			c.ConflictViews = append(c.ConflictViews, loc)
		}
	}
}

func sortedInstructionLocations(views []mapper.InstructionLocation) []mapper.InstructionLocation {
	views = slices.Clone(views)
	slices.SortFunc(views, mapper.InstructionLocation.Compare)
	return slices.Compact(views)
}

func instructionLocationDifference(first, second []mapper.InstructionLocation) []mapper.InstructionLocation {
	second = sortedInstructionLocations(second)
	var result []mapper.InstructionLocation
	for _, loc := range sortedInstructionLocations(first) {
		if _, found := slices.BinarySearchFunc(second, loc, mapper.InstructionLocation.Compare); !found {
			result = append(result, loc)
		}
	}

	return result
}
