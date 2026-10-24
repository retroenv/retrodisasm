package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestRTSTableSources(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9} {
		for _, distance := range []uint16{1, 2, 12, 256} {
			for _, highFirst := range []bool{false, true} {
				low := uint16(0xe200)
				high := uint16(0xe200) + distance
				if highFirst {
					low, high = high, low
				}
				code := []byte{load, byte(high), byte(high >> 8), 0x48, load, byte(low), byte(low >> 8), 0x48}
				table, ok := rtsTableSources(code)
				assert.True(t, ok)
				assert.Equal(t, low, table.low)
				assert.Equal(t, high, table.high)
				count := int(distance)
				stride := 1
				if distance == 1 {
					count = 128
					stride = 2
				}
				assert.Equal(t, count, table.count)
				assert.Equal(t, stride, table.stride)
			}
		}
	}
}

func TestRTSTableSourcesRejectsOtherCode(t *testing.T) {
	code := []byte{0xbd, 0x0c, 0xe2, 0x48, 0xbd, 0, 0xe2, 0x48}
	for size := range code {
		_, ok := rtsTableSources(code[:size])
		assert.False(t, ok)
	}
	for _, index := range []int{0, 3, 4, 7} {
		invalid := bytes.Clone(code)
		invalid[index] = 0xb9
		_, ok := rtsTableSources(invalid)
		assert.False(t, ok)
	}
	for _, high := range []uint16{0xe200, 0xe301} {
		invalid := bytes.Clone(code)
		invalid[1] = byte(high)
		invalid[2] = byte(high >> 8)
		_, ok := rtsTableSources(invalid)
		assert.False(t, ok)
	}
}

func TestRTSTableTargetLimit(t *testing.T) {
	interleaved := rtsJumpTable{
		low:    0xe100,
		high:   0xe101,
		count:  128,
		stride: 2,
	}
	assert.Equal(t, 0xe104, interleaved.targetLimit(0xe104, 0xfffa))
	assert.Equal(t, 0xe104, interleaved.targetLimit(0xe107, 0xe104))
	assert.Equal(t, 0xfffa, interleaved.targetLimit(0xe000, 0xfffa))
	split := rtsJumpTable{
		low:    0xe100,
		high:   0xe102,
		count:  2,
		stride: 1,
	}
	assert.Equal(t, 0, split.targetLimit(0xe103, 0xfffa))
	assert.Equal(t, 0xfffa, split.targetLimit(0xe104, 0xfffa))
}

func TestRTSContinuationTarget(t *testing.T) {
	for _, target := range []uint16{0, 0x8000, 0xe100, 0xe180, 0xfffa} {
		stored := target - 1
		code := []byte{0xa9, byte(stored >> 8), 0x48, 0xa9, byte(stored), 0x48}
		actual, ok := rtsContinuationTarget(code)
		assert.True(t, ok)
		assert.Equal(t, target, actual)
	}
	code := []byte{0xa9, 0xe1, 0x48, 0xa9, 0x7f, 0x48}
	for _, index := range []int{0, 2, 3, 5} {
		invalid := bytes.Clone(code)
		invalid[index] = 0x08
		_, ok := rtsContinuationTarget(invalid)
		assert.False(t, ok)
	}
	for size := range code {
		_, ok := rtsContinuationTarget(code[:size])
		assert.False(t, ok)
	}
	_, ok := rtsContinuationTarget(append(code, 0xea))
	assert.False(t, ok)
}
