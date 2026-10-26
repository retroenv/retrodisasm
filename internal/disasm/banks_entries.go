package disasm

import (
	"context"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/set"
)

func (dis *Disasm) followMappedEntries(ctx context.Context, entries []uint16) error {
	for _, address := range entries {
		dis.AddAddressToParse(address, address, 0, nil, false)
		if err := dis.followExecutionFlow(ctx); err != nil {
			return err
		}
	}

	return nil
}

// followViewCalls finishes each call before a later target can claim its
// return operands. Call addresses are in ascending order.
func (dis *Disasm) followViewCalls(ctx context.Context, view mapper.View) error {
	for _, address := range view.Calls {
		if dis.IsProtectedOperand(address) || slices.Contains(view.Speculative, address) {
			continue
		}
		if info := dis.mapper.OffsetInfo(address); info != nil {
			info.SetType(program.CallDestination)
			dis.branchDestinations.Add(address)
		}

		dis.AddAddressToParse(address, address, 0, nil, false)
		if err := dis.followExecutionFlow(ctx); err != nil {
			return err
		}
	}

	return nil
}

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
	rounds.retainInlineStops(exploration)
	for i, view := range exploration.Views {
		if previous, ok := rounds.discovered[view.Key()]; ok {
			exploration.Views[i] = previous.retainEntries(view)
		}
	}
}

// retainEntries keeps entries from earlier rounds of the same view.
// Additional seeds can make an interrupt's shared mapper state less precise.
// That change must not remove a previously reached entry in a known bank.
// Known instruction addresses also keep their evidence against inferred data.
func (vd viewDiscovery) retainEntries(view mapper.View) mapper.View {
	view.Handlers = slices.Concat(view.Handlers, vd.view.Handlers)
	slices.Sort(view.Handlers)
	view.Handlers = slices.Compact(view.Handlers)
	view.RAMInterrupts = slices.Concat(view.RAMInterrupts, vd.view.RAMInterrupts)
	slices.SortFunc(view.RAMInterrupts, mapper.CompareRAMInterruptPrograms)
	view.RAMInterrupts = slices.Compact(view.RAMInterrupts)
	view.Retained = slices.Concat(view.Retained, vd.view.Retained, vd.view.Entries)
	for _, address := range vd.view.Calls {
		if _, speculative := slices.BinarySearch(vd.view.Speculative, address); !speculative {
			view.Retained = append(view.Retained, address)
		}
	}

	slices.Sort(view.Retained)
	view.Retained = slices.Compact(view.Retained)
	view.KnownCode = slices.Concat(view.KnownCode, vd.view.KnownCode)
	slices.Sort(view.KnownCode)
	view.KnownCode = slices.Compact(view.KnownCode)
	view.Known = len(view.KnownCode)
	view.Code = slices.Concat(view.Code, view.KnownCode)
	slices.Sort(view.Code)
	view.Code = slices.Compact(view.Code)
	previous := slices.Concat(vd.view.Speculative, vd.view.RetainedSpeculative)
	view.RetainedSpeculative = retainSpeculativeEntries(view, previous)

	return view
}

// retainSpeculativeEntries keeps earlier guesses at their original priority.
// A current known entry must not become speculative because of an old guess.
func retainSpeculativeEntries(view mapper.View, previous []uint16) []uint16 {
	current := set.NewFromSlice(slices.Concat(view.KnownCode, view.Handlers, view.Entries,
		view.Calls, view.Retained, view.Speculative))
	var entries []uint16
	for _, address := range slices.Concat(previous, view.RetainedSpeculative) {
		if !current.Contains(address) {
			entries = append(entries, address)
		}
	}

	slices.Sort(entries)

	return slices.Compact(entries)
}
