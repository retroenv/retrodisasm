package romconfig

import (
	"maps"
	"slices"

	"github.com/retroenv/retrogolib/set"
)

// Annotations contains the annotations of program bytes by CPU address.
type Annotations struct {
	Code []Range
	Data []Range

	Labels         map[uint16]string
	Comments       map[uint16]string
	CommentsBefore map[uint16]string
	BlankLines     map[uint16]int

	Operands map[uint16]string
	Bytes    map[uint16]Data
	Words    map[uint16]Data
}

// Spans returns the code and data ranges and the locations of individual entries.
func (an *Annotations) Spans() []Range {
	addresses := set.New[uint16]()
	for _, entries := range []map[uint16]string{an.Labels, an.Comments, an.CommentsBefore, an.Operands} {
		addKeys(addresses, entries)
	}

	addKeys(addresses, an.BlankLines)
	addKeys(addresses, an.Bytes)
	addKeys(addresses, an.Words)

	spans := slices.Concat(an.Code, an.Data)
	for _, address := range set.Sorted(addresses) {
		spans = append(spans, Range{
			Start: address,
			End:   address,
		})
	}

	return spans
}

// ForMapping returns the annotations for one bank mapping. The bank function
// returns the physical PRG bank at a CPU address, or a negative number.
func (cfg *Config) ForMapping(bankAt func(uint16) int) *Config {
	resolved := *cfg
	resolved.Annotations = cfg.clone()

	for _, bank := range slices.Sorted(maps.Keys(cfg.Banks)) {
		resolved.merge(cfg.Banks[bank], func(address uint16) bool {
			return bankAt(address) == bank
		})
	}

	return &resolved
}

// HasRanges reports whether the configuration supplies code or data hints.
func (cfg *Config) HasRanges() bool {
	if len(cfg.Code)+len(cfg.Data) != 0 {
		return true
	}
	for _, entries := range cfg.Banks {
		if len(entries.Code)+len(entries.Data) != 0 {
			return true
		}
	}

	return false
}

// CodeHint reports whether the address is in a code or data range.
// A range that names the bank has priority.
func (cfg *Config) CodeHint(bank int, address uint16) (code, data bool) {
	for _, annotations := range []*Annotations{cfg.Banks[bank], &cfg.Annotations} {
		if annotations == nil {
			continue
		}
		contains := func(rng Range) bool {
			return address >= rng.Start && address <= rng.End
		}
		if slices.ContainsFunc(annotations.Data, contains) {
			return false, true
		}
		if slices.ContainsFunc(annotations.Code, contains) {
			return true, false
		}
	}

	return false, false
}

// BankLabels returns the names of the labels that name a bank. These names
// identify one ROM byte in all mappings.
func (cfg *Config) BankLabels() map[string]uint16 {
	if cfg == nil {
		return nil
	}
	labels := make(map[string]uint16)
	for _, annotations := range cfg.Banks {
		for address, name := range annotations.Labels {
			labels[name] = address
		}
	}

	return labels
}

// Mapped reports whether one mapping contains the full range in the specified bank.
func (rng Range) Mapped(mapped func(uint16) bool) bool {
	for address := int(rng.Start); address <= int(rng.End); address++ {
		if !mapped(uint16(address)) {
			return false
		}
	}

	return true
}

// overlaps reports whether a code or data range shares an address with rng.
func (an *Annotations) overlaps(rng Range) bool {
	overlaps := func(existing Range) bool {
		return rng.Start <= existing.End && rng.End >= existing.Start
	}
	return slices.ContainsFunc(an.Code, overlaps) || slices.ContainsFunc(an.Data, overlaps)
}

// clone returns a copy that merge can change.
func (an *Annotations) clone() Annotations {
	return Annotations{
		Code:           slices.Clone(an.Code),
		Data:           slices.Clone(an.Data),
		Labels:         maps.Clone(an.Labels),
		Comments:       maps.Clone(an.Comments),
		CommentsBefore: maps.Clone(an.CommentsBefore),
		BlankLines:     maps.Clone(an.BlankLines),
		Operands:       maps.Clone(an.Operands),
		Bytes:          maps.Clone(an.Bytes),
		Words:          maps.Clone(an.Words),
	}
}

// merge adds the annotations of a bank at the addresses that map the bank.
// They replace annotations of the same kind that name no bank.
func (an *Annotations) merge(source *Annotations, mapped func(uint16) bool) {
	mergeEntries(an.Labels, source.Labels, mapped)
	mergeEntries(an.Comments, source.Comments, mapped)
	mergeEntries(an.CommentsBefore, source.CommentsBefore, mapped)
	mergeEntries(an.BlankLines, source.BlankLines, mapped)
	mergeEntries(an.Operands, source.Operands, mapped)
	mergeEntries(an.Bytes, source.Bytes, mapped)
	mergeEntries(an.Words, source.Words, mapped)

	for _, ranges := range []struct {
		target *[]Range
		source []Range
	}{{&an.Code, source.Code}, {&an.Data, source.Data}} {
		for _, rng := range ranges.source {
			if !rng.Mapped(mapped) {
				continue
			}
			if an.overlaps(rng) {
				an.Code = excludeRange(an.Code, rng)
				an.Data = excludeRange(an.Data, rng)
			}

			*ranges.target = append(*ranges.target, rng)
		}
	}
}

func newAnnotations() *Annotations {
	return &Annotations{
		Labels:         make(map[uint16]string),
		Comments:       make(map[uint16]string),
		CommentsBefore: make(map[uint16]string),
		BlankLines:     make(map[uint16]int),
		Operands:       make(map[uint16]string),
		Bytes:          make(map[uint16]Data),
		Words:          make(map[uint16]Data),
	}
}

func addKeys[V any](addresses set.Set[uint16], entries map[uint16]V) {
	for address := range entries {
		addresses.Add(address)
	}
}

func mergeEntries[V any](target, source map[uint16]V, mapped func(uint16) bool) {
	for address, value := range source {
		if mapped(address) {
			target[address] = value
		}
	}
}

// excludeRange keeps the parts of the default ranges outside the bank range.
func excludeRange(ranges []Range, override Range) []Range {
	var result []Range
	for _, rng := range ranges {
		if rng.End < override.Start || rng.Start > override.End {
			result = append(result, rng)
			continue
		}
		if rng.Start < override.Start {
			result = append(result, Range{
				Start: rng.Start,
				End:   override.Start - 1,
			})
		}

		if rng.End > override.End {
			result = append(result, Range{
				Start: override.End + 1,
				End:   rng.End,
			})
		}
	}

	return result
}
