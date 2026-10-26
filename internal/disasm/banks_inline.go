package disasm

import (
	"cmp"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
)

// retainInlineStops keeps call boundaries with their retained instructions.
// New seeds can reduce register precision without changing the call's data.
// Executed continuations still pass the normal mapping-flow check.
func (rounds *mappingRounds) retainInlineStops(exploration *mapper.Exploration) {
	if exploration.Limited {
		return
	}
	if rounds.inlineStops == nil {
		rounds.inlineStops = make(map[mapper.InstructionLocation]mapper.Stop)
	}

	stops := make(map[mapper.InstructionLocation]mapper.Stop)
	for _, stop := range exploration.Stops {
		key := mapper.InstructionLocation{
			ROMOffset: stop.Physical,
			Address:   stop.Address,
		}
		stops[key] = stop
		if stop.Inline {
			stop.Windows |= rounds.inlineStops[key].Windows
			rounds.inlineStops[key] = stop
		}
	}

	for key, stop := range rounds.inlineStops {
		stop.Windows |= stops[key].Windows
		stops[key] = stop
	}

	exploration.Stops = make([]mapper.Stop, 0, len(stops))
	for _, stop := range stops {
		exploration.Stops = append(exploration.Stops, stop)
	}

	slices.SortFunc(exploration.Stops, func(a, b mapper.Stop) int {
		return cmp.Or(cmp.Compare(a.Physical, b.Physical), cmp.Compare(a.Address, b.Address))
	})
}
