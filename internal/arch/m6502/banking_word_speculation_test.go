package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

// Guessed callers must not add an unbounded set of indirect targets.
func TestGuessedWordHelperKeepsBoundedPointerTargets(t *testing.T) {
	const helper = 0xe100
	const returns = 0xe200
	const targets = 0xe700
	const pointer = 0x20
	cart := inlineReaderCartridge(0xe000, nil)
	copy(cart.PRG[helper:], []byte{
		0x98, 0x18, 0x65, pointer, 0x85, pointer, 0x90, 2, 0xe6, pointer + 1, 0x60,
	})
	for i := range 4 {
		copy(cart.PRG[returns+i*0x10:], []byte{0x6c, pointer, 0})
		copy(cart.PRG[targets+i*0x10:], []byte{0xea, 0xf8, 0x60})
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for i := range 4 {
		target := uint16(targets + i*0x10)
		saved := target - 1
		regs := registers{y: fullyKnown(1)}
		regs.ram.write(pointer, fullyKnown(byte(saved)))
		regs.ram.write(pointer+1, fullyKnown(byte(saved>>8)))
		ex.callFrom(helper, returnSite{
			context:     rootContext,
			pc:          uint16(returns + i*0x10),
			state:       mem.PowerOn(),
			registers:   regs,
			speculative: true,
		})
		assert.NoError(t, ex.explore(t.Context()))
		reached := false
		for loc := range ex.seen {
			reached = reached || loc.pc == target
		}
		assert.Equal(t, i < 2, reached)
	}
}
