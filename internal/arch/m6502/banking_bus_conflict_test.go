package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestBusConflictStateIsGuess checks a bank write on a board with unknown bus
// conflict wiring. The written value selects bank 2. After a bus conflict with
// the ROM byte at the written address, the value selects bank 0. Only the code
// in bank 2 is a known call target.
func TestBusConflictStateIsGuess(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xc000:], []byte{
		0xa9, 0x02, 0x8d, 0x10, 0xc0, // lda #2, sta $C010
		0x20, 0x00, 0x80, // jsr $8000
		0x4c, 0x08, 0xc0, // jmp to itself
	})
	cart.PRG[0xc010] = 0x01
	cart.PRG[0x0000] = 0x60 // rts in bank 0
	cart.PRG[0x8000] = 0x60 // rts in bank 2
	copy(cart.PRG[0xfffc:], []byte{0x00, 0xc0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	kinds := make(map[int]mapper.LocationKind)
	for mark, kind := range ex.marks {
		if mark.pc == 0x8000 {
			kinds[mem.Mapping(mark.state)[4]] = kind
		}
	}

	assert.Equal(t, mapper.CallLocation, kinds[0x8000])
	kind, marked := kinds[0]
	assert.True(t, !marked || kind == mapper.SpeculativeCallLocation)
}
