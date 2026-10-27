package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestEntryStateKeepsRequiredBindings(t *testing.T) {
	mem := newTestMapper(t, 4, 0x20000)
	caller := mem.PowerOn()
	caller, _ = mem.Write(caller, 0x8000, 6)
	caller, _ = mem.Write(caller, 0x8001, 2)
	caller, _ = mem.Write(caller, 0x8000, 7)
	caller, _ = mem.Write(caller, 0x8001, 3)
	bound := mem.Bind(mem.Inherit(caller, 0), caller, 0xff)

	for _, test := range []struct {
		name    string
		address uint16
		low     int
		high    int
	}{
		{
			name:    "R6 window",
			address: 0x8000,
			low:     0x4000,
			high:    -1,
		},
		{
			name:    "R7 window",
			address: 0xa000,
			low:     -1,
			high:    0x6000,
		},
		{
			name:    "fixed window",
			address: 0xe000,
			low:     -1,
			high:    -1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := mem.EntryState(bound, test.address)
			mapping := mem.Mapping(state.WithoutGuesses())
			assert.Equal(t, test.low, mapping[4])
			assert.Equal(t, test.high, mapping[5])
			assert.Equal(t, 0x1c000, mapping[6])
			assert.Equal(t, 0x1e000, mapping[7])
			assert.False(t, state.known(mmc3Target))
		})
	}

	// A bank written by the function does not depend on its caller.
	written, _ := mem.Write(bound, 0x8001, 4)
	state := mem.EntryState(written, 0xe000)
	assert.Equal(t, 0x8000, mem.Mapping(state.WithoutGuesses())[5])
	assert.Equal(t, caller, mem.EntryState(caller, 0xe000))

	// A required bank guess must not become a known bank.
	bound.guessed |= 1 << mmc3R6
	state = mem.EntryState(bound, 0x8000)
	assert.Equal(t, 0x4000, mem.Mapping(state)[4])
	assert.Equal(t, -1, mem.Mapping(state.WithoutGuesses())[4])
}
