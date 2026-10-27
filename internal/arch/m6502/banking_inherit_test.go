package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreTailReturnKeepsCallerBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	// The first call has an unknown bank. The second call selects bank 2.
	// Neither function writes the mapper. Both jump to the same fixed RTS.
	copy(cart.PRG[0xe000:], []byte{
		0x20, 0, 0x80,
		0xa9, 2, 0x8d, 0, 0xa0,
		0x20, 0, 0x80,
		0x4c, 0x10, 0x80,
	})
	cart.PRG[0xe100] = 0x60
	for _, bank := range []int{2, 3} {
		copy(cart.PRG[bank*0x2000:], []byte{0x4c, 0, 0xe1})
		copy(cart.PRG[bank*0x2000+0x10:], []byte{0xa9, byte(bank), 0x60})
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x2000), 0x8010))
	assert.False(t, markedEntry(mem, ex, lowerBank(3*0x2000), 0x8010))
}

func TestExploreWidenedCallerBanksKeepEntries(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	var reset []byte
	for bank := byte(1); bank <= 4; bank++ {
		reset = append(reset, 0xa9, bank, 0x8d, 0, 0xa0, 0x20, 0, 0x80)
		copy(cart.PRG[int(bank)*0x2000:], []byte{0xa9, bank, 0x60})
	}
	reset = append(reset, 0x40)
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	for bank := 1; bank <= 4; bank++ {
		assert.True(t, markedEntry(mem, ex, lowerBank(bank*0x2000), 0x8000), "bank %d", bank)
	}
}

func TestExploreGuessedCallerKeepsPlausibleEntry(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0x4010:], []byte{0xa9, 2, 0x60})
	cart.PRG[0x4020] = 0x02
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	caller := mem.ResolveGuess(mem.PowerOn(), 0x8000)[2]
	entry := mem.Inherit(caller, 0)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for _, pc := range []uint16{0x8010, 0x8020} {
		ex.widened[ex.wideningKey(flowLocation{
			context: rootContext,
			state:   entry,
			pc:      pc,
		})] = entry
		ex.serve(bankCaller{
			context: rootContext,
			state:   caller,
		}, demand{
			location: flowLocation{
				context: rootContext,
				state:   entry,
				pc:      pc,
			},
			missing: entry.Inherited(),
		})
	}
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8010))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8020))
}
