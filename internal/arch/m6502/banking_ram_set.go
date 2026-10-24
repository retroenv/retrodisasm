package m6502

import (
	"iter"
	"math/bits"
	"unique"
)

// ramInputs identifies RAM bytes. Zero-page bits stay in the state. Other
// bits share immutable storage between states with the same address set.
type ramInputs struct {
	zero [4]uint64
	more unique.Handle[ramInputBits]
}

type ramInputBits [ramAddressCount / 64]uint64

var allRAMInputs = func() ramInputs {
	var inputs ramInputs
	inputs.addRange(0, ramAddressCount)
	return inputs
}()

func (inputs *ramInputs) addRange(start, end uint16) {
	var more ramInputBits
	if inputs.more != (unique.Handle[ramInputBits]{}) {
		more = inputs.more.Value()
	}

	for start < end {
		index := int(start / 64)
		next := min(end, (start/64+1)*64)
		mask := ^uint64(0) << (start % 64)
		if next%64 != 0 {
			mask &= (uint64(1) << (next % 64)) - 1
		}

		if index < len(inputs.zero) {
			inputs.zero[index] |= mask
		} else {
			more[index] |= mask
		}

		start = next
	}

	if more != (ramInputBits{}) {
		inputs.more = unique.Make(more)
	}
}

func (inputs *ramInputs) word(index int) uint64 {
	if index < len(inputs.zero) {
		return inputs.zero[index]
	}
	if inputs.more == (unique.Handle[ramInputBits]{}) {
		return 0
	}
	return inputs.more.Value()[index]
}

func (inputs *ramInputs) contains(address uint16) bool {
	return inputs.word(int(address/64))&(uint64(1)<<(address%64)) != 0
}

func (inputs *ramInputs) add(address uint16) {
	index := int(address / 64)
	bit := uint64(1) << (address % 64)
	if index < len(inputs.zero) {
		inputs.zero[index] |= bit
		return
	}
	var more ramInputBits
	if inputs.more != (unique.Handle[ramInputBits]{}) {
		more = inputs.more.Value()
	}

	if more[index]&bit != 0 {
		return
	}
	more[index] |= bit
	inputs.more = unique.Make(more)
}

func (inputs *ramInputs) union(other ramInputs) ramInputs {
	result := *inputs
	for index := range result.zero {
		result.zero[index] |= other.zero[index]
	}

	if inputs.more == other.more || other.more == (unique.Handle[ramInputBits]{}) {
		return result
	}
	if inputs.more == (unique.Handle[ramInputBits]{}) {
		result.more = other.more
		return result
	}
	left := inputs.more.Value()
	right := other.more.Value()
	for index := range left {
		left[index] |= right[index]
	}

	result.more = unique.Make(left)

	return result
}

func (inputs *ramInputs) intersect(other ramInputs) ramInputs {
	result := *inputs
	for index := range result.zero {
		result.zero[index] &= other.zero[index]
	}

	if inputs.more == other.more {
		return result
	}
	result.more = unique.Handle[ramInputBits]{}
	if inputs.more == (unique.Handle[ramInputBits]{}) || other.more == (unique.Handle[ramInputBits]{}) {
		return result
	}
	left := inputs.more.Value()
	right := other.more.Value()
	for index := range left {
		left[index] &= right[index]
	}

	if left != (ramInputBits{}) {
		result.more = unique.Make(left)
	}

	return result
}

func (inputs *ramInputs) addresses() iter.Seq[uint16] {
	return func(yield func(uint16) bool) {
		var words ramInputBits
		if inputs.more != (unique.Handle[ramInputBits]{}) {
			words = inputs.more.Value()
		}

		copy(words[:], inputs.zero[:])
		limit := len(inputs.zero)
		if inputs.more != (unique.Handle[ramInputBits]{}) {
			limit = len(words)
		}

		for word, mask := range words[:limit] {
			for mask != 0 {
				bit := bits.TrailingZeros64(mask)
				if !yield(uint16(word*64 + bit)) {
					return
				}
				mask &^= uint64(1) << bit
			}
		}
	}
}

func (ram *ramConstants) missing(address uint16) bool {
	return !ram.written.contains(address) && !ram.supplied.contains(address)
}
