package emulation

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/set"
)

func operandViewsWithoutCode(operands, code set.Set[mapper.InstructionLocation]) []mapper.InstructionLocation {
	var views []mapper.InstructionLocation
	for view := range operands {
		if !code.Contains(view) {
			views = append(views, view)
		}
	}

	slices.SortFunc(views, mapper.InstructionLocation.Compare)

	return views
}
