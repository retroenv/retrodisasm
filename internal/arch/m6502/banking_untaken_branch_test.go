package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestUntakenBranchKeepsStaticCodeWithoutExecutingIt(t *testing.T) {
	for _, speculative := range []bool{false, true} {
		cart := counterLoopCartridge([]byte{0x60})
		copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xc9, 1, 0xf0, 3, 0x60, 0xea, 0xea,
			0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		ex.enqueue(flowLocation{
			context:     rootContext,
			state:       mem.PowerOn(),
			pc:          0xe000,
			speculative: speculative,
		}, registers{})
		assert.NoError(t, ex.explore(t.Context()))
		assert.True(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe009))
		for loc := range ex.seen {
			assert.NotEqual(t, uint16(0xe009), loc.pc)
		}
		assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	}
}

func TestUntakenBranchRequiresPlausibleForwardTarget(t *testing.T) {
	for _, delta := range []byte{0, 0xfa, 3} {
		cart := counterLoopCartridge([]byte{0x60})
		copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xc9, 1, 0xf0, delta, 0x60})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		loc := flowLocation{
			context: rootContext,
			state:   mem.PowerOn(),
			pc:      0xe004,
		}
		next := loc
		next.pc += 2
		ex.markUntakenBranch(loc, next, flowInstruction{
			op:      cpu6502.Opcodes[0xf0],
			operand: uint16(delta),
		})
		assert.Empty(t, ex.marks)
	}
}
