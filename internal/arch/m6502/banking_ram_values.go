package m6502

import (
	"iter"
	"unique"
)

// ramValues shares equal blocks between analysis states. A write replaces
// one block. The zero handle represents a block with no known values.
type ramValues [4]unique.Handle[ramBlock]

type ramBlock [64]knownByte

func (values *ramValues) read(address byte) knownByte {
	block := values[address/64]
	if block == (unique.Handle[ramBlock]{}) {
		return knownByte{}
	}
	return block.Value()[address%64]
}

func (values *ramValues) write(address byte, value knownByte) {
	var block ramBlock
	if handle := values[address/64]; handle != (unique.Handle[ramBlock]{}) {
		block = handle.Value()
	}
	if block[address%64] == value {
		return
	}
	block[address%64] = value
	values[address/64] = shareRAMBlock(block)
}

func (values *ramValues) entries() iter.Seq2[byte, knownByte] {
	return func(yield func(byte, knownByte) bool) {
		for index, handle := range values {
			if handle == (unique.Handle[ramBlock]{}) {
				continue
			}
			for offset, value := range handle.Value() {
				if value != (knownByte{}) && !yield(byte(index*64+offset), value) {
					return
				}
			}
		}
	}
}

// selectInputs copies only the requested bytes and shares each block once.
func (values *ramValues) selectInputs(inputs ramInputs) ramValues {
	var result ramValues
	for index, handle := range values {
		mask := inputs[index]
		if mask == 0 || handle == (unique.Handle[ramBlock]{}) {
			continue
		}
		if mask == ^uint64(0) {
			result[index] = handle
			continue
		}
		block := handle.Value()
		for offset := range block {
			if mask&(uint64(1)<<offset) == 0 {
				block[offset] = knownByte{}
			}
		}
		result[index] = shareRAMBlock(block)
	}
	return result
}

func (values *ramValues) join(other ramValues) ramValues {
	var result ramValues
	for index, left := range values {
		right := other[index]
		if left == right {
			result[index] = left
			continue
		}
		if left == (unique.Handle[ramBlock]{}) || right == (unique.Handle[ramBlock]{}) {
			continue
		}
		block, second := left.Value(), right.Value()
		for offset := range block {
			block[offset] = joinKnown(block[offset], second[offset])
		}
		result[index] = shareRAMBlock(block)
	}
	return result
}

func (values *ramValues) afterCall(exit ramValues, written [4]uint64) ramValues {
	var result ramValues
	for index, handle := range values {
		writes := written[index]
		if writes == ^uint64(0) || handle == exit[index] {
			result[index] = exit[index]
			continue
		}
		var caller, returned ramBlock
		if handle != (unique.Handle[ramBlock]{}) {
			caller = handle.Value()
		}
		if exit[index] != (unique.Handle[ramBlock]{}) {
			returned = exit[index].Value()
		}
		for offset, value := range returned {
			if value == (knownByte{}) && writes&(uint64(1)<<offset) == 0 {
				returned[offset] = caller[offset]
			}
		}
		result[index] = shareRAMBlock(returned)
	}
	return result
}

func shareRAMBlock(block ramBlock) unique.Handle[ramBlock] {
	if block == (ramBlock{}) {
		return unique.Handle[ramBlock]{}
	}
	return unique.Make(block)
}
