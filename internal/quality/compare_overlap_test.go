package quality

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestCompareReviewsRawOverlapChanges(t *testing.T) {
	bank := testBank(code(0xa9, 0x98), code(0x60))
	bank.ROMOffset = 0x4000
	bank.Offsets[0].SetType(program.CodeAsData)
	bank.Offsets[1] = program.Offset{
		Data: []byte{0x98},
		Code: "tya",
		Type: program.CodeOffset,
	}
	bank.Offsets[2].Code = "rts"
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	sample := Sample{Opcodes: []int{0x4000, 0x4001, 0x4002}}
	before := Measure(app, sample)
	bank.Offsets[0].Data = bank.Offsets[0].Data[:1]
	after := Measure(app, sample)
	assert.Empty(t, before.RawOverlaps)
	assert.Equal(t, []int{0x4000}, after.RawOverlaps)
	assert.Equal(t, before.Decoded, after.Decoded)
	assert.Equal(t, before.Raw, after.Raw)
	assert.Equal(t, before.Warnings, after.Warnings)
	assert.Equal(t, before.CodeViews, after.CodeViews)

	for _, pair := range [][2]Coverage{{before, after}, {after, before}} {
		change, err := Compare(pair[0], pair[1])
		assert.NoError(t, err)
		assert.False(t, change.Regressed())
		assert.True(t, change.NeedsReview())
		assert.Equal(t, pair[1].RawOverlaps, change.AddedRawOverlaps)
		assert.Equal(t, pair[0].RawOverlaps, change.RemovedRawOverlaps)
	}
}

func TestCompareRawOverlapsNormalizesWithoutMutation(t *testing.T) {
	before := Measure(&program.Program{}, Sample{})
	before.RawOverlaps = []int{4, 2, 2}
	after := before
	after.RawOverlaps = []int{2, 6, 6}
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []int{6}, change.AddedRawOverlaps)
	assert.Equal(t, []int{4}, change.RemovedRawOverlaps)
	assert.Equal(t, []int{4, 2, 2}, before.RawOverlaps)
	assert.Equal(t, []int{2, 6, 6}, after.RawOverlaps)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())

	after.RawOverlaps = []int{2, 4}
	change, err = Compare(before, after)
	assert.NoError(t, err)
	assert.Empty(t, change.AddedRawOverlaps)
	assert.Empty(t, change.RemovedRawOverlaps)
	assert.False(t, change.NeedsReview())
}
