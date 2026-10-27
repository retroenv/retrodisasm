package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestViewEntryBoundaryWaitsForInstructionAnalysis(t *testing.T) {
	mem := newTestMapper(t, 9, 0x10000)
	for _, kind := range []LocationKind{EntryLocation, CallLocation, HandlerLocation, SpeculativeLocation} {
		builder := mem.NewViewBuilder()
		state := mem.PowerOn()
		builder.Add(state, 0xe100, kind)
		view := builder.Views()[0]
		assert.Equal(t, []uint16{0xe100}, view.Code)
		assert.Equal(t, []uint16{0xe100}, view.EntryOnly)
		builder.Add(state, 0xe100, SpeculativeCodeLocation)
		view = builder.Views()[0]
		assert.Equal(t, []uint16{0xe100}, view.Code)
		assert.Empty(t, view.EntryOnly)
		builder.Add(state, 0xe100, kind)
		assert.Empty(t, builder.Views()[0].EntryOnly)
	}
}
