package disasm

import (
	"context"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/set"
)

func (dis *Disasm) followRetainedCode(ctx context.Context) error {
	if len(dis.retained) == 0 {
		return nil
	}
	dis.protectParsedOperands()
	defer func() { dis.protectedOperands = nil }()
	return dis.followCodeHints(ctx, dis.retained)
}

func (dis *Disasm) protectParsedOperands() {
	dis.protectedOperands = set.New[uint16]()
	for address := range dis.offsetsParsed {
		info := dis.mapper.OffsetInfo(address)
		if info == nil || info.Code == "" {
			continue
		}
		for i := 1; i < len(info.Data); i++ {
			dis.protectedOperands.Add(address + uint16(i))
		}
	}
}

func (rounds *mappingRounds) retainEntries(exploration *mapper.Exploration) {
	for i, view := range exploration.Views {
		if previous, ok := rounds.discovered[view.Key()]; ok {
			exploration.Views[i] = previous.retainEntries(view)
		}
	}
}

// retainEntries keeps known entries from earlier rounds of the same view.
// Additional seeds can make an interrupt's shared mapper state less precise.
// That change must not remove a previously reached entry in a known bank.
func (vd viewDiscovery) retainEntries(view mapper.View) mapper.View {
	view.Handlers = slices.Concat(view.Handlers, vd.view.Handlers)
	slices.Sort(view.Handlers)
	view.Handlers = slices.Compact(view.Handlers)
	view.Retained = slices.Concat(view.Retained, vd.view.Retained, vd.view.Entries)
	for _, address := range vd.view.Calls {
		if _, speculative := slices.BinarySearch(vd.view.Speculative, address); !speculative {
			view.Retained = append(view.Retained, address)
		}
	}
	slices.Sort(view.Retained)
	view.Retained = slices.Compact(view.Retained)
	return view
}
