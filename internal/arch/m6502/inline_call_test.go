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
		assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == 0x6000
		}, 0xa000))
		for loc := range ex.seen {
			assert.False(t, loc.pc >= 0xe003 && loc.pc < 0xe003+uint16(size))
		}
	}
}

func TestExploreInlineBankOperand(t *testing.T) {
	for _, start := range []uint16{0xe000, 0xe0f8, 0xe0fa, 0xe0fb} {
		for _, tail := range []bool{false, true} {
			cart := &cartridge.Cartridge{
				Mapper: 4,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[start:], []byte{
				0xa9, 5, 0x48,
				0x20, 0, 0xe2, 0, 0xa0, 3,
				0x20, 0, 0xe2, 0, 0xa0, 4,
				0x68, 0x8d, 1, 0x80, 0x4c, 0, 0xa0,
			})
			copy(cart.PRG[0xe200:], []byte{
				0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
				0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
				0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
				0xa9, 7, 0x8d, 0, 0x80,
				0xa0, 3, 0xb1, 0x16, 0x8d, 1, 0x80,
				0x20, 0, 0xe3, 0x60,
			})
			if tail {
				cart.PRG[0xe21f] = 0x4c
			}
			cart.PRG[0xe300] = 0x60
			cart.PRG[0xa000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{byte(start), byte(start >> 8)})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[5] == 0x6000
			}, start+9))
			assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[5] == 0x8000
			}, start+9))
			assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[5] == 0x8000
			}, start+15))
			assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[5] == 0x6000
			}, start+15))
			assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[5] == 0xa000
			}, 0xa000))
			for loc := range ex.seen {
				assert.False(t, loc.pc >= start+6 && loc.pc < start+9)
				assert.False(t, loc.pc >= start+12 && loc.pc < start+15)
			}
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

func TestExploreInlineOperandInCallerBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x20, 0, 0xa0,
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 4, 0x8d, 1, 0x80, 0x20, 0, 0xa0, 0x60,
	})
	copy(cart.PRG[0x6000:], []byte{0x20, 0, 0xe1, 0, 0x80, 1, 0x4c, 0, 0x80})
	copy(cart.PRG[0x8000:], []byte{0x20, 0, 0xe1, 0, 0x80, 2, 0x4c, 0, 0x80})
	copy(cart.PRG[0xe100:], []byte{
		0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
		0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
		0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
		0xa9, 6, 0x8d, 0, 0x80,
		0xa0, 3, 0xb1, 0x16, 0x8d, 1, 0x80, 0x60,
	})
	cart.PRG[0x2000] = 0x60
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	for _, pair := range [][2]int{{0x2000, 0x6000}, {0x4000, 0x8000}} {
		assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[4] == pair[0] && key[5] == pair[1]
		}, 0x8000))
	}
}

func TestRegisterReturnAddressAdvance(t *testing.T) {
	for _, highX := range []bool{false, true} {
		for _, size := range []byte{1, 2, 3, 7, 0xff} {
			for _, pointer := range []byte{4, 0x16, 0xfe, 0xff} {
				code := registerReturnTestCode(pointer, size, highX)
				assert.Equal(t, uint16(size), returnAddressAdvance(code))
				assert.Equal(t, uint16(0), returnAddressAdvance(code[:len(code)-1]))
			}
		}
	}
}

func TestRegisterReturnAddressAdvanceRejectsOtherStackCode(t *testing.T) {
	code := registerReturnTestCode(0x16, 2, false)
	for _, index := range []int{0, 5, 6, 8, 9, 12, 13, 14, 15, 16, 17, 18, 19} {
		invalid := bytes.Clone(code)
		invalid[index] = 0xff
		assert.Equal(t, uint16(0), returnAddressAdvance(invalid), "byte %d", index)
	}
	code[11] = 0
	assert.Equal(t, uint16(0), returnAddressAdvance(code))
}

func TestExploreRegisterAdjustedInlineReturn(t *testing.T) {
	for _, highX := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 4,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x02, 0x02,
			0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x4c, 0, 0xa0})
		helper := append(registerReturnTestCode(0x16, 2, highX), 0x60)
		copy(cart.PRG[0xe100:], helper)
		cart.PRG[0x6000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == 0x6000
		}, 0xa000))
		for loc := range ex.seen {
			assert.False(t, loc.pc >= 0xe003 && loc.pc < 0xe005)
		}
	}
}

func registerReturnTestCode(pointer, size byte, highX bool) []byte {
	code := []byte{0x68, 0x85, pointer, 0x68, 0x85, pointer + 1,
		0xa8, 0xa5, pointer, 0x18, 0x69, size, 0xaa, 0x90, 1, 0xc8, 0x98, 0x48, 0x8a, 0x48}
	if highX {
		code[6] = 0xaa
		code[12] = 0xa8
		code[15] = 0xe8
		code[16] = 0x8a
		code[18] = 0x98
	}

	return code
}

func TestInlineCallTargetNeedsTwoOperandBytes(t *testing.T) {
	ar := &Arch6502{
		dis: &mockDisasm{
			rom: registerReturnTestCode(0x16, 1, false),
		},
	}
	assert.Equal(t, uint16(0), ar.inlineCallDataSize(0x8000))
}
