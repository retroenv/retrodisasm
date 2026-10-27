package disasm

import (
	"context"
	"fmt"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/set"
)

// fillAliasViews decodes missing called entries at the selected output origin.
// Only entry addresses come from another view. Instructions are decoded again.
// Current code and data annotations keep their priority.
func (dis *Disasm) fillAliasViews(ctx context.Context, exploration mapper.Exploration, index *explorationIndex,
	merger *programMerger) error {

	views := make(map[mapper.ViewKey]mapper.View, len(exploration.Views))
	for _, view := range exploration.Views {
		views[view.Key()] = view
	}

	for _, key := range merger.selectedAliasViews() {
		entries := merger.aliasEntries(merger.views[key])
		if len(entries) == 0 {
			continue
		}
		view := views[key]
		next, err := dis.newViewAnalysis(ctx, view, index, index.viewStops(view.Mapping))
		if err != nil {
			return err
		}
		next.retainedSpeculative = slices.Concat(next.retainedSpeculative, entries)
		app, err := next.analyze(ctx)
		if err != nil {
			return fmt.Errorf("analyzing bank %d aliases at $%04X: %w", view.Bank, view.Origin, err)
		}
		if err := qualifyBankSymbols(app); err != nil {
			return err
		}
		merger.add(app, key, view.Known, len(view.Hints))
	}

	return nil
}

func (pm *programMerger) selectedAliasViews() []mapper.ViewKey {
	var keys []mapper.ViewKey
	for _, canonical := range pm.physical {
		if len(pm.origins[canonical.ID]) < 2 {
			continue
		}
		if base := pm.baseView(canonical); base != nil {
			keys = append(keys, mapper.ViewKey{
				Bank:   base.ID,
				Origin: base.BaseAddress,
			})
		}
	}

	return keys
}

func (pm *programMerger) aliasEntries(base *program.PRGBank) []uint16 {
	entries := set.New[uint16]()
	for _, origin := range pm.origins[base.ID] {
		key := mapper.ViewKey{
			Bank:   base.ID,
			Origin: origin,
		}
		source := pm.views[key]
		if source == nil || source == base {
			continue
		}
		for index, info := range source.Offsets {
			if index >= len(base.Offsets) || info.Code == "" || len(info.Data) == 0 ||
				!info.IsType(program.CallDestination) || info.IsType(program.CodeAsData) {

				continue
			}
			target := base.Offsets[index]
			if len(target.Data) == 0 ||
				target.IsType(program.CodeOffset|program.CodeAsData|program.FunctionReference|program.JumpTable|program.ExpressionData) {

				continue
			}
			entries.Add(base.BaseAddress + uint16(index))
		}
	}

	return set.Sorted(entries)
}
