package quality

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestCompareReviewsRemovedCPUView(t *testing.T) {
	bank := decodedTestBank(code(0x60))
	alias := aliasBank(bank, 0xa000)
	app := testProgram(bank, alias)
	before := Measure(app, opcodeSample(0))
	app.PRG = app.PRG[:1]
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, before.Decoded, after.Decoded)
	assert.Empty(t, change.Lost)
	assert.Empty(t, change.RemovedUnobserved)
	assert.Empty(t, change.AddedWarnings)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []CodeView{decodedView(0, 0xa000)}, change.RemovedCodeViews)
	assert.Empty(t, change.AddedCodeViews)
	change, err = Compare(after, before)
	assert.NoError(t, err)
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []CodeView{decodedView(0, 0xa000)}, change.AddedCodeViews)
}

func TestCompareReviewsDecodedCPUViewLoss(t *testing.T) {
	bank := decodedTestBank(code(0x2c, 0, 0))
	alias := aliasBank(bank, 0xa000)
	app := testProgram(bank, alias)
	before := Measure(app, opcodeSample(0))
	alias.Offsets[0].SetType(program.CodeAsData)
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, before.Decoded, after.Decoded)
	assert.Empty(t, change.Lost)
	assert.Empty(t, change.AddedWarnings)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []CodeView{decodedView(0, 0xa000)}, change.RemovedCodeViews)
	assert.Equal(t, []CodeView{rawView(0, 0xa000)}, change.AddedCodeViews)
}

func TestCodeViewsKeepPhysicalBanksAndCPUOrigins(t *testing.T) {
	bank := decodedTestBank(code(0x60))
	alias := aliasBank(bank, 0xa000)
	alias.ID = 3
	other := *bank
	other.ROMOffset = 0x4000
	duplicate := *bank
	duplicate.ID = 7
	app := testProgram(&other, alias, &duplicate, bank, alias)
	before := Measure(app, Sample{})
	assert.Equal(t, []CodeView{
		decodedView(0, 0x8000),
		decodedView(0, 0xa000),
		decodedView(0x4000, 0x8000),
	}, before.CodeViews)
	app.PRG = []*program.PRGBank{bank, alias, &other}
	after := Measure(app, Sample{})
	assert.Equal(t, before, after)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.False(t, change.NeedsReview())
}

func TestCompareCodeViewsNormalizesWithoutMutation(t *testing.T) {
	decoded := decodedView(1, 0x8001)
	raw := rawView(1, 0x8001)
	other := decodedView(0, 0xa000)
	before := Measure(&program.Program{}, Sample{})
	before.CodeViews = []CodeView{decoded, other, raw, decoded}
	after := before
	after.CodeViews = []CodeView{other, raw, decoded}
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.False(t, change.NeedsReview())
	assert.Equal(t, []CodeView{decoded, other, raw, decoded}, before.CodeViews)
	assert.Equal(t, []CodeView{other, raw, decoded}, after.CodeViews)
	after.CodeViews = []CodeView{other, raw}
	change, err = Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, []CodeView{decoded}, change.RemovedCodeViews)
	assert.True(t, change.NeedsReview())
}

// decodedView returns an output view that the output writes as an
// instruction.
func decodedView(romOffset int, address uint16) CodeView {
	return CodeView{
		ROMOffset: romOffset,
		Address:   address,
		Decoded:   true,
	}
}

// rawView returns an output view that the output writes as raw bytes.
func rawView(romOffset int, address uint16) CodeView {
	return CodeView{
		ROMOffset: romOffset,
		Address:   address,
	}
}
