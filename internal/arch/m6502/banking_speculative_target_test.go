package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestSpeculativeTransferCannotEstablishUnofficialEntry(t *testing.T) {
	for _, branch := range []byte{0x20, 0x4c} {
		for _, test := range []struct {
			speculative bool
			hinted      bool
			unofficial  bool
		}{
			{speculative: true, unofficial: true},
			{speculative: true},
			{unofficial: true},
			{speculative: true, unofficial: true, hinted: true},
		} {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe100:], []byte{branch, 0, 0xc2, 0x60})
			opcode := byte(0xea)
			if test.unofficial {
				opcode = 0x1a
			}
			copy(cart.PRG[0xc200:], []byte{opcode, 0x60})
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			hints := mapper.ExplorationHints{}
			if test.hinted {
				hints.CodeHint = targetCodeHint
			}
			ex := newMappingExplorer(mem, hints, false)
			ex.seedEntries([]mapper.Entry{{State: mem.PowerOn(), Address: 0xe100, Speculative: test.speculative}})
			assert.NoError(t, ex.explore(t.Context()))
			want := !test.speculative || !test.unofficial || test.hinted
			assert.Equal(t, want, markedEntry(mem, ex, func(_ mapper.Mapping) bool {
				return true
			}, 0xc200))
		}
	}
}

func targetCodeHint(address uint16) program.OffsetType {
	if address == 0xc200 {
		return program.CodeOffset
	}
	return program.UnknownOffset
}
