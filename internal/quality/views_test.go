package quality

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestCompareReviewsRemovedCPUView(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	alias := *bank
	alias.BaseAddress = 0xa000
	app := &program.Program{
		PRG: []*program.PRGBank{bank, &alias},
	}
	before := Measure(app, Sample{Opcodes: []int{0}})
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
	assert.Equal(t, []CodeView{{ROMOffset: 0, Address: 0xa000, Decoded: true}}, change.RemovedCodeViews)
	assert.Empty(t, change.AddedCodeViews)
	change, err = Compare(after, before)
	assert.NoError(t, err)
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []CodeView{{ROMOffset: 0, Address: 0xa000, Decoded: true}}, change.AddedCodeViews)
}

func TestCompareReviewsDecodedCPUViewLoss(t *testing.T) {
	bank := testBank(code(0x2c, 0, 0))
	bank.Offsets[0].Code = "bit $0000"
	alias := *bank
	alias.BaseAddress = 0xa000
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	app := &program.Program{
		PRG: []*program.PRGBank{bank, &alias},
	}
	before := Measure(app, Sample{Opcodes: []int{0}})
	alias.Offsets[0].SetType(program.CodeAsData)
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Equal(t, before.Decoded, after.Decoded)
	assert.Empty(t, change.Lost)
	assert.Empty(t, change.AddedWarnings)
	assert.False(t, change.Regressed())
	assert.True(t, change.NeedsReview())
	assert.Equal(t, []CodeView{{ROMOffset: 0, Address: 0xa000, Decoded: true}}, change.RemovedCodeViews)
	assert.Equal(t, []CodeView{{ROMOffset: 0, Address: 0xa000}}, change.AddedCodeViews)
}

func TestCodeViewsKeepPhysicalBanksAndCPUOrigins(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	alias := *bank
	alias.ID = 3
	alias.BaseAddress = 0xa000
	other := *bank
	other.ROMOffset = 0x4000
	duplicate := *bank
	duplicate.ID = 7
	app := &program.Program{
		PRG: []*program.PRGBank{&other, &alias, &duplicate, bank, &alias},
	}
	before := Measure(app, Sample{})
	assert.Equal(t, []CodeView{
		{ROMOffset: 0, Address: 0x8000, Decoded: true},
		{ROMOffset: 0, Address: 0xa000, Decoded: true},
		{ROMOffset: 0x4000, Address: 0x8000, Decoded: true},
	}, before.CodeViews)
	app.PRG = []*program.PRGBank{bank, &alias, &other}
	after := Measure(app, Sample{})
	assert.Equal(t, before, after)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.False(t, change.NeedsReview())
}

func TestCompareCodeViewsNormalizesWithoutMutation(t *testing.T) {
	decoded := CodeView{
		ROMOffset: 1,
		Address:   0x8001,
		Decoded:   true,
	}
	raw := decoded
	raw.Decoded = false
	other := CodeView{
		ROMOffset: 0,
		Address:   0xa000,
		Decoded:   true,
	}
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
