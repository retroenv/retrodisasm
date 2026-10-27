package quality

import (
	"fmt"
	"io"
)

func (c Coverage) writeOperandViews(w io.Writer) error {
	if len(c.Sample.OperandViews) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(w, "quality: executed operand CPU views %d, conflicting code starts %d\n",
		len(c.Sample.OperandViews), len(c.ConflictViews)); err != nil {
		return fmt.Errorf("writing operand CPU views: %w", err)
	}
	return writeViewExamples(w, "operand conflict CPU view", c.ConflictViews)
}
