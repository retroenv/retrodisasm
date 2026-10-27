package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestSplitTableSources(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9, 0xbe, 0xbc} {
		store := byte(0x85)
		switch load {
		case 0xbe:
			store = 0x86
		case 0xbc:
			store = 0x84
		}
		for _, pointer := range []uint16{0x16, 0xff, 0x6038, 0x60ff} {
			for _, highFirst := range []bool{false, true} {
				for _, reversedArrays := range []bool{false, true} {
					low := uint16(0xe200)
					high := uint16(0xe204)
					if reversedArrays {
						low, high = high, low
					}
					ptrHigh := pointer&0xff00 | uint16(byte(pointer+1))
					first := splitTablePair(load, store, low, pointer)
					second := splitTablePair(load, store, high, ptrHigh)
					if highFirst {
						first, second = second, first
					}
					table, ok := splitTableSources(append(first, second...), pointer)
					assert.True(t, ok)
					assert.Equal(t, low, table.low)
					assert.Equal(t, high, table.high)
					assert.Equal(t, uint16(4), table.count)
				}
			}
		}
	}
}

func TestSplitTableSourcesRejectsOtherCode(t *testing.T) {
	code := []byte{0xbd, 0, 0xe2, 0x85, 0x16, 0xbd, 4, 0xe2, 0x85, 0x17}
	for _, index := range []int{0, 3, 4, 5, 8, 9} {
		invalid := bytes.Clone(code)
		invalid[index] = 0xff
		_, ok := splitTableSources(invalid, 0x16)
		assert.False(t, ok, "byte %d", index)
	}
	for size := range code {
		_, ok := splitTableSources(code[:size], 0x16)
		assert.False(t, ok)
	}
	for _, distance := range []uint16{0, 1, 257, 0x1000} {
		invalid := bytes.Clone(code)
		table := uint16(0xe200) + distance
		invalid[6] = byte(table)
		invalid[7] = byte(table >> 8)
		_, ok := splitTableSources(invalid, 0x16)
		assert.False(t, ok)
	}
	// Each load must use the same index, and no instruction can follow
	// the pointer stores before the indirect jump.
	invalid := bytes.Clone(code)
	invalid[5] = 0xb9
	_, ok := splitTableSources(invalid, 0x16)
	assert.False(t, ok)
	_, ok = splitTableSources(append(code, 0xe8), 0x16)
	assert.False(t, ok)
}

func TestSplitTableContains(t *testing.T) {
	table := splitJumpTable{
		low:   0xe204,
		high:  0xe200,
		count: 4,
	}
	for address := uint16(0xe200); address < 0xe208; address++ {
		assert.True(t, table.contains(address))
	}
	assert.False(t, table.contains(0xe1ff))
	assert.False(t, table.contains(0xe208))
}

func splitTablePair(load, store byte, table, pointer uint16) []byte {
	code := []byte{load, byte(table), byte(table >> 8), store, byte(pointer)}
	if pointer > 0xff {
		code[3] += 8
		code = append(code, byte(pointer>>8))
	}
	return code
}

// splitTableSources reads the separate table arrays of two load/store pairs.
func splitTableSources(code []byte, pointer uint16) (splitJumpTable, bool) {
	low, high, ok := pointerTableSources(code, pointer)
	if !ok {
		return splitJumpTable{}, false
	}
	return splitTableRanges(low, high)
}
