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
				low, high := uint16(0xe200), uint16(0xe200)+distance
				if highFirst {
					low, high = high, low
				}
				code := []byte{load, byte(high), byte(high >> 8), 0x48, load, byte(low), byte(low >> 8), 0x48}
				table, ok := rtsTableSources(code)
				assert.True(t, ok)
				assert.Equal(t, low, table.low)
				assert.Equal(t, high, table.high)
				count, stride := int(distance), 1
				if distance == 1 {
					count, stride = 128, 2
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
		invalid[1], invalid[2] = byte(high), byte(high>>8)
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
