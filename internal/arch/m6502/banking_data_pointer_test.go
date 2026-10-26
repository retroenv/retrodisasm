package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestTableDataPointerDispatch(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9} {
		for _, absolute := range []bool{false, true} {
			for _, call := range []bool{false, true} {
				t.Run(fmt.Sprintf("%02X/%t/%t", load, absolute, call), func(t *testing.T) {
					mem, ex := exploreTestCart(t, tableDataPointerCart(load, absolute, call), mapper.ExplorationHints{})
					assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
					assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
					assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
				})
			}
		}
	}
}

func tableDataPointerCart(load byte, absolute, call bool) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 8 {
		cart.PRG[bank*0x2000] = 0x40
	}
	transfer := byte(0xaa)
	if load == 0xb9 {
		transfer = 0xa8
	}
	reset := []byte{0xad, 0x16, 0x40, 0x29, 1, 0x0a, transfer}
	store := byte(0x85)
	if absolute {
		store = 0x8d
	}
	body := []byte{load, 0, 0xe4, store, 0x10}
	if absolute {
		body = append(body, 0)
	}
	body = append(body, load, 1, 0xe4, store, 0x11)
	if absolute {
		body = append(body, 0)
	}
	body = append(body, 0xa0, 0, 0xb1, 0x10, 0x85, 0x20, 0xc8, 0xb1, 0x10, 0x85, 0x21)
	if call {
		reset = append(reset, 0x20, 0, 0xe1)
		copy(cart.PRG[0xe100:], append(body, 0x60))
	} else {
		reset = append(reset, body...)
	}
	copy(cart.PRG[0xe000:], append(reset, 0x6c, 0x20, 0))
	copy(cart.PRG[0xe400:], []byte{0, 0xe5, 0x10, 0xe5})
	copy(cart.PRG[0xe500:], []byte{0, 0xe2})
	copy(cart.PRG[0xe510:], []byte{0x10, 0xe2})
	copy(cart.PRG[0xe200:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xe210:], []byte{0xa9, 3, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}
