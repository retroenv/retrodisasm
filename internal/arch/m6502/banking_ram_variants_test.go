package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestUnknownRAMInputKeepsKnownVariantBudget(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60})
	for i := range 4 {
		cart.PRG[0xe200+i*0x100] = 0x60
	}

	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for i := range 4 {
		var regs registers
		if i != 0 {
			regs.ram.write(0x10, fullyKnown(byte(i)))
		}
		pc := uint16(0xe200 + i*0x100)
		ex.callFrom(0xe100, returnSite{
			context:   rootContext,
			pc:        pc,
			state:     mem.PowerOn(),
			registers: regs,
		})
		assert.NoError(t, ex.explore(t.Context()))
		found := false
		for loc, returned := range ex.seen {
			if loc.context == rootContext && loc.pc == pc {
				found = true
				want := knownByte{}
				if i > 0 && i <= widenLimit {
					want = fullyKnown(byte(i))
				} else if i > widenLimit {
					want = knownByte{
						mask: 0xfc,
					}
				}
				assert.Equal(t, want, returned.a)
			}
		}

		assert.True(t, found)
	}
}
