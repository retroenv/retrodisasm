package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

// Functions at the same CPU address can read different RAM bytes.
func TestRAMInputsStayInTheirFunctionBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60})
	copy(cart.PRG[0x2000:], []byte{0xa5, 0x11, 0x8d, 0, 0xa0, 0x60})
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x10, 0xa9, 1, 0x85, 0x11,
		0xa9, 0, 0x8d, 0, 0xa0, 0x20, 0, 0x80,
		0xa9, 1, 0x8d, 0, 0xa0, 0x20, 0, 0x80, 0x60,
	})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	banks := set.New[int]()
	for key, id := range ex.contexts {
		if key.entry.pc != 0x8000 || !ex.currentInputs(id) {
			continue
		}
		physical, mapped := mem.Mapping(key.entry.state).Physical(key.entry.pc)
		assert.True(t, mapped)
		banks.Add(physical)
		own := uint16(0x10)
		other := uint16(0x11)
		if physical == 0x2000 {
			own, other = other, own
		}
		assert.True(t, key.registers.ram.supplied.contains(own))
		assert.False(t, key.registers.ram.supplied.contains(other), "bank %04X requests another function's RAM", physical)
	}
	assert.Len(t, banks, 2)
}

func TestRAMInputsKeepUnknownEntryBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 8 {
		cart.PRG[bank*0x2000] = 0x60
	}
	copy(cart.PRG, []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60})
	copy(cart.PRG[0x2000:], []byte{0xa5, 0x11, 0x8d, 0, 0xa0, 0x60})
	copy(cart.PRG[0xe100:], []byte{
		0xa9, 0, 0x85, 0x10, 0xa9, 1, 0x85, 0x11,
		0xad, 0x16, 0x40, 0x8d, 0, 0xa0, 0x20, 0, 0x80, 0x60,
	})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe1})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	found := false
	for key, inputs := range ex.ramNeeds {
		if key.Address != 0x8000 || key.ROMOffset >= 0 {
			continue
		}
		found = true
		assert.True(t, inputs.contains(0x10))
		assert.True(t, inputs.contains(0x11))
	}
	assert.True(t, found)
}
