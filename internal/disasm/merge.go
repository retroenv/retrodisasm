package disasm

import (
	"cmp"
	"maps"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
)

// bankLabel holds the names that an analysis set at one offset of a bank.
type bankLabel struct {
	index int
	names []string
}

// programMerger merges the analyses of all bank views into one program. Each
// analysis supplies the code of its own view. The other banks that it maps
// only supply labels, because the analysis does not decode their code in
// all states that the program runs them in. Each physical bank is written at
// an origin selected from execution, code size, and instruction quality.
// Views of the bank at other origins only add symbols.
type programMerger struct {
	app      *program.Program
	physical []*program.PRGBank
	vectors  int // ROM offset of the interrupt vectors at power-on, or -1

	views   map[mapper.ViewKey]*program.PRGBank
	known   map[mapper.ViewKey]int // explored instructions of each view in a known bank
	hints   map[mapper.ViewKey]int // instructions of each view that an emulator executed
	labels  map[mapper.ViewKey][]bankLabel
	origins map[int][]uint16 // origins of each physical bank in order of discovery

	constants map[int]map[string]uint16 // bank constants by physical bank
	variables map[int]map[string]uint16 // bank variables by physical bank
}

// viewScore is the score of a view for the choice of the output origin.
type viewScore struct {
	hints int // instructions that an emulator executed
	code  int // code bytes, plus two for each instruction in a known bank
}

func newProgramMerger() *programMerger {
	return &programMerger{
		vectors: -1,

		views:     make(map[mapper.ViewKey]*program.PRGBank),
		known:     make(map[mapper.ViewKey]int),
		hints:     make(map[mapper.ViewKey]int),
		labels:    make(map[mapper.ViewKey][]bankLabel),
		origins:   make(map[int][]uint16),
		constants: make(map[int]map[string]uint16),
		variables: make(map[int]map[string]uint16),
	}
}

// add merges the analysis of a view into the result. Known is the number of
// explored instructions of the view in states that select the bank without
// a guess, and hints is the number of instructions that an emulator executed.
func (pm *programMerger) add(next *program.Program, owned mapper.ViewKey, known, hints int) {
	pm.known[owned] = known
	pm.hints[owned] = hints
	if pm.app == nil || holdsVectors(next, owned) {
		pm.setBase(next)
	} else {
		maps.Copy(pm.app.Constants, next.Constants)
		maps.Copy(pm.app.Variables, next.Variables)
	}

	for _, bank := range next.PRG {
		key := viewKey(bank.ID, bank.BaseAddress)
		copyInto(pm.constants, bank.ID, bank.Constants)
		copyInto(pm.variables, bank.ID, bank.Variables)

		if key == owned {
			pm.views[key] = bank
			pm.addOrigin(key)
			continue
		}
		if labels := collectLabels(bank); len(labels) > 0 {
			pm.labels[key] = append(pm.labels[key], labels...)
			pm.addOrigin(key)
		}
	}
}

// setBase makes the program the base of the result. The base supplies the
// handlers and the list of physical banks.
func (pm *programMerger) setBase(next *program.Program) {
	if pm.app != nil {
		maps.Copy(next.Constants, pm.app.Constants)
		maps.Copy(next.Variables, pm.app.Variables)
	}

	pm.app = next
	pm.physical = pm.physical[:0]
	for i, bank := range next.PRG {
		if i == bank.ID {
			pm.physical = append(pm.physical, bank)
		}
	}
}

func (pm *programMerger) addOrigin(key mapper.ViewKey) {
	if !slices.Contains(pm.origins[key.Bank], key.Origin) {
		pm.origins[key.Bank] = append(pm.origins[key.Bank], key.Origin)
	}
}

// result returns the base program with one merged bank for each physical bank.
func (pm *programMerger) result(prg []byte) *program.Program {
	merged := make([]*program.PRGBank, 0, len(pm.physical))
	for i, canonical := range pm.physical {
		base := pm.baseView(canonical)
		if base == nil {
			end := len(prg)
			if i+1 < len(pm.physical) {
				end = pm.physical[i+1].ROMOffset
			}

			base = canonical
			fillRawBank(base, prg[base.ROMOffset:end])
		}

		for _, origin := range pm.origins[canonical.ID] {
			key := viewKey(canonical.ID, origin)
			if origin == base.BaseAddress {
				applyLabels(base, pm.labels[key])
				continue
			}
			// A view at another CPU origin cannot place its code or labels
			// at the output location. References to its labels stay valid
			// as constants.
			if view := pm.views[key]; view != nil {
				convertOriginLabels(view)
				maps.Copy(base.Constants, view.Constants)
			}

			for _, label := range pm.labels[key] {
				for _, name := range label.names {
					base.Constants[name] = origin + uint16(label.index)
				}
			}
		}

		maps.Copy(base.Constants, pm.constants[canonical.ID])
		maps.Copy(base.Variables, pm.variables[canonical.ID])
		splitLabeledRecords(base)
		merged = append(merged, base)
	}

	pm.app.PRG = merged

	return pm.app
}

// baseView returns the analyzed view of a physical bank at its output
// origin, or nil if no analysis owns a view of the bank. The view that holds
// the interrupt vectors at power-on is at the origin of the vectors. Other
// banks start with the origin that has the highest score. Ties keep the
// canonical origin. A cleaner view can replace it if it keeps the decoded
// instructions and has no less bank evidence.
func (pm *programMerger) baseView(canonical *program.PRGBank) *program.PRGBank {
	key := viewKey(canonical.ID, canonical.BaseAddress)
	base := pm.views[key]
	score := viewScore{
		code: -1,
	}
	if base != nil {
		score = pm.viewScore(key, base)
	}

	for _, origin := range pm.origins[canonical.ID] {
		key := viewKey(canonical.ID, origin)
		view := pm.views[key]
		if view == nil {
			continue
		}
		if pm.holdsPowerOnVectors(canonical) && bankHoldsVectors(view) {
			return view
		}
		if next := pm.viewScore(key, view); next.compare(score) > 0 {
			base = view
			score = next
		}
	}

	return pm.cleanerView(base)
}

// compare orders the scores. The code that an emulator executed shows the
// origin of the bank, and the other code only decides between views with the
// same number of hints.
func (s viewScore) compare(other viewScore) int {
	return cmp.Or(cmp.Compare(s.hints, other.hints), cmp.Compare(s.code, other.code))
}

// viewScore returns the score of a view. An instruction has approximately
// two bytes. Code in a guessed bank can be data that decodes as code at the
// wrong origin.
func (pm *programMerger) viewScore(key mapper.ViewKey, view *program.PRGBank) viewScore {
	return viewScore{
		hints: pm.hints[key],
		code:  codeBytes(view) + 2*pm.known[key],
	}
}

// holdsPowerOnVectors reports whether the physical bank holds the interrupt
// vectors at power-on. A program can select the bank in other windows also,
// but the code of the bank runs at the origin of the vectors.
func (pm *programMerger) holdsPowerOnVectors(canonical *program.PRGBank) bool {
	return pm.vectors >= canonical.ROMOffset && pm.vectors < canonical.ROMOffset+len(canonical.Offsets)
}

// holdsVectors reports whether the view that the program owns holds the
// interrupt vectors.
func holdsVectors(app *program.Program, owned mapper.ViewKey) bool {
	for _, bank := range app.PRG {
		if bank.ID == owned.Bank && bank.BaseAddress == owned.Origin {
			return bankHoldsVectors(bank)
		}
	}

	return false
}

// bankHoldsVectors reports whether the bank holds the interrupt vectors at
// the end of the address space.
func bankHoldsVectors(bank *program.PRGBank) bool {
	return bank.HasVectors && int(bank.BaseAddress)+len(bank.Offsets) == 0x10000
}

// viewKey returns the key of the view of the physical bank at the CPU origin.
func viewKey(bank int, origin uint16) mapper.ViewKey {
	return mapper.ViewKey{
		Bank:   bank,
		Origin: origin,
	}
}

// collectLabels returns the labels and aliases of a bank.
func collectLabels(bank *program.PRGBank) []bankLabel {
	var labels []bankLabel
	for i, info := range bank.Offsets {
		if info.Label == "" && len(info.Aliases) == 0 {
			continue
		}
		var names []string
		if info.Label != "" {
			names = append(names, info.Label)
		}

		names = append(names, info.Aliases...)
		labels = append(labels, bankLabel{
			index: i,
			names: names,
		})
	}

	return labels
}

// applyLabels adds the names to the offsets of the bank. A name that the
// offset already has is not added again. Imported names inside decoded
// instructions become address constants and do not split the instructions.
func applyLabels(bank *program.PRGBank, labels []bankLabel) {
	if len(labels) == 0 {
		return
	}
	operands := instructionOperands(bank)
	for _, label := range labels {
		if label.index >= len(bank.Offsets) {
			continue
		}
		info := &bank.Offsets[label.index]
		for _, name := range label.names {
			if name == info.Label || slices.Contains(info.Aliases, name) {
				continue
			}
			if operands[label.index] {
				bank.Constants[name] = bank.BaseAddress + uint16(label.index)
				continue
			}
			if info.Label == "" {
				info.Label = name
			} else {
				info.Aliases = append(info.Aliases, name)
			}
		}
	}
}

func instructionOperands(bank *program.PRGBank) []bool {
	operands := make([]bool, len(bank.Offsets))
	for i, info := range bank.Offsets {
		if info.Code == "" {
			continue
		}
		end := min(i+len(info.Data), len(operands))
		for j := i + 1; j < end; j++ {
			operands[j] = true
		}
	}

	return operands
}

func copyInto(target map[int]map[string]uint16, id int, values map[string]uint16) {
	if len(values) == 0 {
		return
	}
	if target[id] == nil {
		target[id] = make(map[string]uint16)
	}

	maps.Copy(target[id], values)
}

func codeBytes(bank *program.PRGBank) int {
	count := 0
	for _, info := range bank.Offsets {
		if info.IsType(program.CodeOffset) && !info.IsType(program.CodeAsData) {
			count += len(info.Data)
		}
	}

	return count
}

// fillRawBank sets the bytes of a bank that no mapping selected as data.
func fillRawBank(bank *program.PRGBank, data []byte) {
	bank.Offsets = make([]program.Offset, len(data))
	for i := range bank.Offsets {
		info := &bank.Offsets[i]
		info.Address = bank.BaseAddress + uint16(i)
		info.Data = data[i : i+1]
		info.SetType(program.DataOffset)
	}
}
