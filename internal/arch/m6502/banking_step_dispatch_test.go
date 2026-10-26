package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type stepDispatchTest struct {
	load      byte
	store     byte
	transfer  byte
	step      byte
	firstHigh bool
	absolute  bool
}

func TestSteppedDispatchKeepsCallerRAM(t *testing.T) {
	for _, test := range stepDispatchCases() {
		for _, firstHigh := range []bool{false, true} {
			for _, absolute := range []bool{false, true} {
				test.firstHigh = firstHigh
				test.absolute = absolute
				t.Run(fmt.Sprintf("%02X/%02X/%t/%t", test.load, test.step, firstHigh, absolute), func(t *testing.T) {
					mem, ex := exploreTestCart(t, stepDispatchCartridge(test), mapper.ExplorationHints{})
					assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
					assert.True(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe300))
					assert.True(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe320))
					assert.False(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe340))
				})
			}
		}
	}
}

func stepDispatchCases() []stepDispatchTest {
	return []stepDispatchTest{
		{
			load:     0xbd,
			store:    0x85,
			transfer: 0xaa,
			step:     0xe8,
		},
		{
			load:     0xbd,
			store:    0x85,
			transfer: 0xaa,
			step:     0xca,
		},
		{
			load:     0xb9,
			store:    0x85,
			transfer: 0xa8,
			step:     0xc8,
		},
		{
			load:     0xb9,
			store:    0x85,
			transfer: 0xa8,
			step:     0x88,
		},
		{
			load:     0xbe,
			store:    0x86,
			transfer: 0xa8,
			step:     0xc8,
		},
		{
			load:     0xbe,
			store:    0x86,
			transfer: 0xa8,
			step:     0x88,
		},
		{
			load:     0xbc,
			store:    0x84,
			transfer: 0xaa,
			step:     0xe8,
		},
		{
			load:     0xbc,
			store:    0x84,
			transfer: 0xaa,
			step:     0xca,
		},
	}
}

func anyStepDispatchMapping(mapper.Mapping) bool {
	return true
}

func stepDispatchCartridge(test stepDispatchTest) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	reset := []byte{0xa9, 2, 0x85, 0x10, 0xad, 0x16, 0x40, 0x0a}
	decrement := test.step == 0xca || test.step == 0x88
	if decrement {
		reset = append(reset, 0x09, 1)
	}
	reset = append(reset, test.transfer, 0x20, 0, 0xe1, 0x60)
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[0xe100:], stepDispatchBody(test))
	table := []byte{0, 0xe3, 0x20, 0xe3, 0, 0, 0x40, 0xe3}
	if test.firstHigh != decrement {
		for i := 0; i < len(table); i += 2 {
			table[i], table[i+1] = table[i+1], table[i]
		}
	}
	copy(cart.PRG[0xe200:], table)
	for _, target := range []int{0xe300, 0xe320, 0xe340} {
		copy(cart.PRG[target:], []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	}
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}

func stepDispatchBody(test stepDispatchTest) []byte {
	first := byte(0x40)
	second := byte(0x41)
	if test.firstHigh {
		first, second = second, first
	}
	store := test.store
	if test.absolute {
		store += 8
	}
	body := []byte{test.load, 0, 0xe2, store, first}
	if test.absolute {
		body = append(body, 0)
	}
	body = append(body, test.step, test.load, 0, 0xe2, store, second)
	if test.absolute {
		body = append(body, 0)
	}

	return append(body, 0x6c, 0x40, 0)
}
