package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestBankHelperCannotProveUnofficialCallInOldBank(t *testing.T) {
	for _, hinted := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 111,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG, []byte{0x20, 0x14, 0x80, 0x60})
		copy(cart.PRG[0x8000:], []byte{0x60, 0xa9, 2, 0x60})
		copy(cart.PRG[0x6000:], []byte{0x20, 0, 0xe1, 0x20, 1, 0x80, 0x60})
		copy(cart.PRG[0x6100:], []byte{0xa9, 1, 0x8d, 0, 0x50, 0x60})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		dis.explorationComplete = true
		dis.explored = set.New[uint64]()
		dis.knownExplored = set.New[uint64]()
		if hinted {
			dis.mapper.OffsetInfo(0x8001).CodeHint = program.CodeOffset
		}

		assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe000}))
		assert.Equal(t, hinted, dis.mapper.OffsetInfo(0x8001).IsType(program.CodeAsData))
	}
}
