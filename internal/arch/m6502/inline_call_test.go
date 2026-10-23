package m6502

import (
	"bytes"
	"testing"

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

func TestReturnAddressAdvanceRejectsOtherStackCode(t *testing.T) {
	code := []byte{0x68, 0x85, 0x16, 0x68, 0x85, 0x17, 0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
		0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48}
	for _, index := range []int{0, 5, 7, 8, 10, 11, 13, 15, 16, 17, 18} {
		invalid := bytes.Clone(code)
		invalid[index] = 0xff
		assert.Equal(t, uint16(0), returnAddressAdvance(invalid), "byte %d", index)
	}
}
