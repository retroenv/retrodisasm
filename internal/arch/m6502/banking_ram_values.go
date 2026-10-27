package m6502

import (
	"iter"
	"unique"
)

const ramAddressCount = 0x2800

// ramValues shares equal blocks between analysis states. A write replaces
// one block. The zero handle represents a block with no known values.
type ramValues struct {
	zero [4]unique.Handle[ramBlock]
	more unique.Handle[ramPages]
}

type ramPages [ramAddressCount / 256]unique.Handle[ramPage]
type ramPage [4]unique.Handle[ramBlock]

type ramBlock [64]knownByte

func (values *ramValues) read(address uint16) knownByte {
	block := values.block(int(address / 64))
	if block == (unique.Handle[ramBlock]{}) {
		return knownByte{}
	}
	return block.Value()[address%64]
}

func (values *ramValues) write(address uint16, value knownByte) {
	var block ramBlock
	if handle := values.block(int(address / 64)); handle != (unique.Handle[ramBlock]{}) {
		block = handle.Value()
	}

	if block[address%64] == value {
		return
	}
	block[address%64] = value
	values.setBlock(int(address/64), shareRAMBlock(block))
}

func (values *ramValues) entries() iter.Seq2[uint16, knownByte] {
	return func(yield func(uint16, knownByte) bool) {
		for index, handle := range values.blocks() {
			if handle == (unique.Handle[ramBlock]{}) {
				continue
			}
			for offset, value := range handle.Value() {
				if value != (knownByte{}) && !yield(uint16(index*64+offset), value) {
					return
				}
			}
		}
	}
}

// selectInputs copies only the requested bytes and shares each block once.
func (values *ramValues) selectInputs(inputs ramInputs) ramValues {
	var result ramValues
	for index, handle := range values.blocks() {
		mask := inputs.word(index)
		if mask == 0 || handle == (unique.Handle[ramBlock]{}) {
			continue
		}
		if mask == ^uint64(0) {
			result.setBlock(index, handle)
			continue
		}
		block := handle.Value()
		for offset := range block {
			if mask&(uint64(1)<<offset) == 0 {
				block[offset] = knownByte{}
			}
		}

		result.setBlock(index, shareRAMBlock(block))
	}

	return result
}

func (values *ramValues) join(other ramValues) ramValues {
	if *values == other {
		return *values
	}
	var result ramValues
	for index, left := range values.zero {
		result.zero[index] = joinRAMBlock(left, other.zero[index])
	}

	if values.more == other.more {
		result.more = values.more
		return result
	}
	if values.more == (unique.Handle[ramPages]{}) || other.more == (unique.Handle[ramPages]{}) {
		return result
	}
	original := values.more.Value()
	pages := original
	second := other.more.Value()
	for index, left := range pages {
		pages[index] = joinRAMPage(left, second[index])
	}

	switch {
	case pages == original:
		result.more = values.more
	case pages == second:
		result.more = other.more
	case pages != (ramPages{}):
		result.more = unique.Make(pages)
	}

	return result
}

func (values *ramValues) afterCall(exit ramValues, written ramInputs) ramValues {
	result := *values
	for index, handle := range values.blocks() {
		returned := exit.block(index)
		if handle == returned {
			continue
		}
		writes := written.word(index)
		var block ramBlock
		if returned != (unique.Handle[ramBlock]{}) {
			block = returned.Value()
		}

		for offset, value := range handle.Value() {
			if block[offset] == (knownByte{}) && writes&(uint64(1)<<offset) == 0 {
				block[offset] = value
			}
		}

		result.setBlock(index, shareRAMBlock(block))
	}

	for index, handle := range exit.blocks() {
		if values.block(index) == (unique.Handle[ramBlock]{}) {
			result.setBlock(index, handle)
		}
	}

	return result
}

func (values *ramValues) block(index int) unique.Handle[ramBlock] {
	if index < len(values.zero) {
		return values.zero[index]
	}
	if values.more == (unique.Handle[ramPages]{}) {
		return unique.Handle[ramBlock]{}
	}
	page := values.more.Value()[index/4]
	if page == (unique.Handle[ramPage]{}) {
		return unique.Handle[ramBlock]{}
	}
	return page.Value()[index%4]
}

func (values *ramValues) setBlock(index int, handle unique.Handle[ramBlock]) {
	if index < len(values.zero) {
		values.zero[index] = handle
		return
	}
	var pages ramPages
	if values.more != (unique.Handle[ramPages]{}) {
		pages = values.more.Value()
	}

	var page ramPage
	if pages[index/4] != (unique.Handle[ramPage]{}) {
		page = pages[index/4].Value()
	}

	if page[index%4] == handle {
		return
	}
	page[index%4] = handle
	if page == (ramPage{}) {
		pages[index/4] = unique.Handle[ramPage]{}
	} else {
		pages[index/4] = unique.Make(page)
	}

	if pages == (ramPages{}) {
		values.more = unique.Handle[ramPages]{}
	} else {
		values.more = unique.Make(pages)
	}
}

func (values *ramValues) blocks() iter.Seq2[int, unique.Handle[ramBlock]] {
	return func(yield func(int, unique.Handle[ramBlock]) bool) {
		for index, handle := range values.zero {
			if handle != (unique.Handle[ramBlock]{}) && !yield(index, handle) {
				return
			}
		}

		if values.more == (unique.Handle[ramPages]{}) {
			return
		}
		for pageIndex, page := range values.more.Value() {
			if page == (unique.Handle[ramPage]{}) {
				continue
			}
			for index, handle := range page.Value() {
				if handle != (unique.Handle[ramBlock]{}) && !yield(pageIndex*4+index, handle) {
					return
				}
			}
		}
	}
}

func shareRAMBlock(block ramBlock) unique.Handle[ramBlock] {
	if block == (ramBlock{}) {
		return unique.Handle[ramBlock]{}
	}
	return unique.Make(block)
}

// joinRAMPage shares the page after all of its blocks have been joined.
func joinRAMPage(left, right unique.Handle[ramPage]) unique.Handle[ramPage] {
	if left == right {
		return left
	}
	if left == (unique.Handle[ramPage]{}) || right == (unique.Handle[ramPage]{}) {
		return unique.Handle[ramPage]{}
	}
	original := left.Value()
	page := original
	second := right.Value()
	for index, block := range page {
		page[index] = joinRAMBlock(block, second[index])
	}

	if page == original {
		return left
	}
	if page == second {
		return right
	}
	if page == (ramPage{}) {
		return unique.Handle[ramPage]{}
	}
	return unique.Make(page)
}

func joinRAMBlock(left, right unique.Handle[ramBlock]) unique.Handle[ramBlock] {
	if left == right {
		return left
	}
	if left == (unique.Handle[ramBlock]{}) || right == (unique.Handle[ramBlock]{}) {
		return unique.Handle[ramBlock]{}
	}
	original := left.Value()
	block := original
	second := right.Value()
	for offset, value := range block {
		block[offset] = joinKnown(value, second[offset])
	}

	// Reuse an input handle to avoid hashing the same block again.
	if block == original {
		return left
	}
	if block == second {
		return right
	}

	return shareRAMBlock(block)
}
