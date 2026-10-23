package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestReturnAddressAdvance(t *testing.T) {
	for _, size := range []byte{2, 3} {
		for _, pair := range [][2]byte{{0xa8, 0x98}, {0xaa, 0x8a}} {
			for _, pointer := range []byte{4, 0x16, 0xfe, 0xff} {
				code := []byte{
					0x85, 0x10, 0x84, 0x12,
					0x68, 0x85, pointer, 0x68, 0x85, pointer + 1,
					0xa5, pointer, 0x18, 0x69, size, pair[0],
					0xa5, pointer + 1, 0x69, 0, 0x48, pair[1], 0x48,
				}
				assert.Equal(t, uint16(size), returnAddressAdvance(code))
				assert.Equal(t, uint16(size), returnAddressAdvance(code[4:]))
				assert.Equal(t, uint16(0), returnAddressAdvance(code[:len(code)-1]))
			}
		}
	}
}

func TestExploreInlineReturnMapping(t *testing.T) {
	for _, size := range []byte{2, 3} {
		cart := &cartridge.Cartridge{
			Mapper: 4,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0, 0xa0, 3})
		copy(cart.PRG[0xe003+int(size):], []byte{0xa9, 3, 0x8d, 1, 0x80, 0x4c, 0, 0xa0})
		copy(cart.PRG[0xe100:], []byte{
			0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
			0xa5, 0x16, 0x18, 0x69, size, 0xa8,
			0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
			0xa9, 7, 0x8d, 0, 0x80, 0x60,
		})
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool { return key[5] == 0x6000 }, 0xa000))
		for loc := range ex.seen {
			assert.False(t, loc.pc >= 0xe003 && loc.pc < 0xe003+uint16(size))
		}
	}
}

func TestReturnAddressAdvanceRejectsOtherStackCode(t *testing.T) {
	code := []byte{0x68, 0x85, 0x16, 0x68, 0x85, 0x17, 0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
		0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48}
	for _, index := range []int{0, 5, 7, 8, 10, 11, 13, 15, 16, 17, 18} {
		invalid := bytes.Clone(code)
		invalid[index] = 0xff
		assert.Equal(t, uint16(0), returnAddressAdvance(invalid), "byte %d", index)
	}
}
