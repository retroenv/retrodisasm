package quality

import (
	"fmt"
	"io"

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
	if err := writeViewExamples(w, "raw CPU view", c.RawViews); err != nil {
		return err
	}
	return writeViewExamples(w, "missing CPU view", c.MissingViews)
}

// writeViewExamples writes the first CPU views of a list. Each line starts
// with the name.
func writeViewExamples(w io.Writer, name string, views []mapper.InstructionLocation) error {
	for _, loc := range firstExamples(views) {
		if _, err := fmt.Fprintf(w, "quality:   %s ROM $%06X CPU $%04X\n", name, loc.ROMOffset, loc.Address); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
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
		starts[loc] = max(starts[loc], startKind(view.Decoded))
	}

	views := measureStarts(starts, c.Sample.Views, c.Sample.OperandViews)
	c.DecodedViews = views.decoded
	c.RawViews = views.raw
	c.MissingViews = views.missing
	c.ConflictViews = views.conflicts
}

func sortedInstructionLocations(views []mapper.InstructionLocation) []mapper.InstructionLocation {
	return sortedSet(views, mapper.InstructionLocation.Compare)
}

func instructionLocationDifference(first, second []mapper.InstructionLocation) []mapper.InstructionLocation {
	return setDifference(first, second, mapper.InstructionLocation.Compare)
}
