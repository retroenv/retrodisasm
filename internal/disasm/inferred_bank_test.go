package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestBankHelperCannotProveUnofficialCallInOldBank(t *testing.T) {
	for _, hinted := range []bool{false, true} {
		cart := newBankedCartridge(gtromMapper)
		copy(cart.PRG, []byte{0x20, 0x14, 0x80, 0x60})
		copy(cart.PRG[0x8000:], []byte{0x60, 0xa9, 2, 0x60})
		copy(cart.PRG[0x6000:], []byte{0x20, 0, 0xe1, 0x20, 1, 0x80, 0x60})
		copy(cart.PRG[0x6100:], []byte{0xa9, 1, 0x8d, 0, 0x50, 0x60})
		dis := newNESTestProgram(t, cart)
		setEmptyExploration(dis)
		if hinted {
			dis.mapper.OffsetInfo(0x8001).CodeHint = program.CodeOffset
		}

		assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe000}))
		assert.Equal(t, hinted, dis.mapper.OffsetInfo(0x8001).IsType(program.CodeAsData))
	}
}
