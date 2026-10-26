package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestInferredRAMInterruptHintKeepsItsPointerUse(t *testing.T) {
	for _, vector := range []uint16{0, cpu6502.ResetAddress, cpu6502.NMIAddress} {
		cart := ramInterruptTestCart(0x300, []byte{
			0xa9, 0x4c, 0x8d, 0, 3, 0xa9, 0, 0x8d, 1, 3,
			0xa9, 0xe2, 0x8d, 2, 3, 0xad, 0x16, 0x40, 0x8d, 0, 3,
			0xa9, 0, 0x8d, 3, 3, 0xa9, 0x80, 0x8d, 4, 3, 0x60,
		})
		copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x6c, 3, 3})
		copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})
		ar := &Arch6502{}
		mem, err := mapper.New(ar, cart)
		assert.NoError(t, err)
		hints := mapper.ExplorationHints{
			Entries: []mapper.Entry{{
				State:       mem.PowerOn(),
				Address:     0xe100,
				Speculative: true,
				Vector:      vector,
			}},
		}
		ex, err := ar.explore(t.Context(), mem, hints)
		assert.NoError(t, err)
		assert.Equal(t, vector == cpu6502.NMIAddress, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	}
}
