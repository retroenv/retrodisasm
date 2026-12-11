package emulation

import (
	"context"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
)

func TestRunRejectsIncompleteScripts(t *testing.T) {
	cart := newCartridge(0, 0x8000, 0x2000)
	copy(cart.PRG, []byte{0x4c, 0, 0x80})
	copy(cart.PRG[0x7ffc:], []byte{0, 0x80})
	opts := Options{
		Frames:  600,
		Timeout: time.Nanosecond,
	}
	result, err := Run(t.Context(), cart, opts)
	assert.ErrorContains(t, err, "timeout")
	assert.Equal(t, uint64(0), result.Frames)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = Run(ctx, cart, opts)
	assert.ErrorContains(t, err, "context canceled")

	opts.Frames = 216001
	_, err = Run(t.Context(), cart, opts)
	assert.ErrorContains(t, err, "216000")
}

// The longest script used to hide a shorter script in the same sample.
func TestMergeResultsRejectsOneShortScript(t *testing.T) {
	result, err := mergeResults([]Result{
		{Frames: 600, Code: []int{1}},
		{Frames: 599, Code: []int{2}},
	}, 600)
	assert.ErrorContains(t, err, "599 of 600")
	assert.Equal(t, Result{}, result)
}
