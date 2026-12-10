package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type splitDispatchRAMCase struct {
	load     byte
	store    byte
	transfer byte
	pointer  uint16
	reverse  bool
}

func TestExploreSplitDispatchKeepsRAMInputs(t *testing.T) {
	for _, test := range splitDispatchRAMCases() {
		t.Run(fmt.Sprintf("%02x-%04x", test.load, test.pointer), func(t *testing.T) {
			low := test.pointer
			high := test.pointer&0xff00 | uint16(byte(test.pointer+1))
			first := uint16(0xe080)
			second := uint16(0xe082)
			if test.reverse {
				low, high = high, low
				first, second = second, first
			}
			cart := splitDispatchTestCart([]byte{
				0xa9, 2, 0x85, 0x10, 0xa5, 0x11, 0x29, 1, test.transfer,
				test.load, byte(first), byte(first >> 8), test.store + 8, byte(low), byte(low >> 8),
				test.load, byte(second), byte(second >> 8), test.store + 8, byte(high), byte(high >> 8),
				0x6c, byte(test.pointer), byte(test.pointer >> 8),
			})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			for _, target := range []uint16{0xe100, 0xe110} {
				assert.True(t, markedEntry(mem, ex, func(_ mapper.Mapping) bool {
					return true
				}, target))
			}
		})
	}
}

func splitDispatchRAMCases() []splitDispatchRAMCase {
	return []splitDispatchRAMCase{
		{
			load:     0xbd,
			store:    0x85,
			transfer: 0xaa,
			pointer:  0x20,
		},
		{
			load:     0xb9,
			store:    0x85,
			transfer: 0xa8,
			pointer:  0x20,
		},
		{
			load:     0xbe,
			store:    0x86,
			transfer: 0xa8,
			pointer:  0x20,
		},
		{
			load:     0xbc,
			store:    0x84,
			transfer: 0xaa,
			pointer:  0x20,
		},
		{
			load:     0xbd,
			store:    0x85,
			transfer: 0xaa,
			pointer:  0xff,
			reverse:  true,
		},
		{
			load:     0xbe,
			store:    0x86,
			transfer: 0xa8,
			pointer:  0x60ff,
			reverse:  true,
		},
	}
}

func TestSplitDispatchRequiresExecutedPointerStores(t *testing.T) {
	cart := splitDispatchTestCart([]byte{0x6c, 0x20, 0})
	copy(cart.PRG[0xdff6:], []byte{0xbd, 0x80, 0xe0, 0x85, 0x20, 0xbd, 0x82, 0xe0, 0x85, 0x21})
	copy(cart.PRG[0xe200:], []byte{0xa5, 0x12, 0x85, 0x20, 0x85, 0x21, 0x4c, 0, 0xe0})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe2})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.False(t, markedEntry(mem, ex, func(_ mapper.Mapping) bool {
		return true
	}, 0xe100))
}

func TestSplitDispatchIndexBounds(t *testing.T) {
	evenIndex := knownByte{
		mask: 0xfe,
	}
	assert.True(t, splitDispatchIndexBounded(evenIndex, 2))
	assert.False(t, splitDispatchIndexBounded(evenIndex, 1))
	assert.True(t, splitDispatchIndexBounded(fullyKnown(5), 6))
	assert.False(t, splitDispatchIndexBounded(fullyKnown(5), 5))
	assert.True(t, splitDispatchIndexBounded(knownByte{}, 256))
	assert.False(t, splitDispatchIndexBounded(knownByte{}, 255))
}

func splitDispatchTestCart(code []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0xe080:], []byte{0, 0x10, 0xe1, 0xe1})
	for _, target := range []int{0xe100, 0xe110} {
		copy(cart.PRG[target:], []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	}
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}
