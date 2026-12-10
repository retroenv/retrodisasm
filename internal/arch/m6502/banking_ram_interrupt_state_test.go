package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMInterruptDiscoveredByAnotherHandler(t *testing.T) {
	cart := ramInterruptTestCart(0xe200, []byte{0x60})
	copy(cart.PRG[0xfffe:], []byte{0, 3})
	copy(cart.PRG[0xe200:], []byte{
		0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3,
		0xa9, 0xe3, 0x8d, 2, 3, 0x40,
	})
	cart.PRG[0xe300] = 0x40
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
		return true
	}, 0xe300))
}

func TestRAMInterruptTrampolineUsesCommonMapperState(t *testing.T) {
	cart := ramInterruptTestCart(0x300, []byte{
		0xa9, 0, 0x8d, 0, 0xa0,
		0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3,
		0xa9, 0x80, 0x8d, 2, 3, 0xa9, 2, 0x8d, 0, 0xa0, 0x60,
	})
	cart.PRG[0] = 0x40
	cart.PRG[0x4000] = 0x40
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}

func TestRAMInterruptRequiresKnownWriter(t *testing.T) {
	cart := ramInterruptTestCart(0xb00, nil)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	for _, speculative := range []bool{true, false} {
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		work := flowWork{
			location: flowLocation{
				context:     rootContext,
				state:       mem.PowerOn(),
				pc:          0xe000,
				speculative: speculative,
			},
		}
		ins := flowInstruction{
			op:      cpu6502.Opcodes[0x8d],
			operand: 0x302,
			size:    3,
		}
		after := registers{}
		after.ram.write(0x300, fullyKnown(0x4c))
		after.ram.write(0x301, fullyKnown(0))
		after.ram.write(0x302, fullyKnown(0xe2))
		assert.False(t, ex.observeRAMInterrupt(work, ins, after))
		assert.Equal(t, !speculative, len(ex.ramInterrupts) == 1)
	}
}
