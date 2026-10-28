package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestViewIndirectTargetsRequireKnownMapping(t *testing.T) {
	mem := newTestMapper(t, 9, 0x10000)
	for _, address := range []uint16{0x8000, 0xe100} {
		for _, state := range mem.ResolveGuess(mem.PowerOn(), 0x8000) {
			builder := mem.NewViewBuilder()
			builder.Add(state, address, SpeculativeLocation)
			before := builder.Views()[0]
			builder.AddIndirectTarget(state, address)
			view := builder.Views()[0]
			assert.Equal(t, before.Mapping, view.Mapping)
			assert.Equal(t, before.State, view.State)
			assert.Equal(t, before.Speculative, view.Speculative)
			assert.Empty(t, view.KnownCode)
			if address == 0xe100 {
				assert.Equal(t, []uint16{address}, view.IndirectTargets)
			} else {
				assert.Empty(t, view.IndirectTargets)
			}
		}
	}
}
