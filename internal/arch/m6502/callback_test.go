package m6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestLiteralStore(t *testing.T) {
	for _, pair := range [][2]byte{{0xa9, 0x85}, {0xa2, 0x86}, {0xa0, 0x84}} {
		for _, absolute := range []bool{false, true} {
			code := []byte{pair[0], 0xab, pair[1], 0x19}
			want := uint16(0x19)
			if absolute {
				code[2] += 8
				code = append(code, 0x60)
				want = 0x6019
			}
			for size := range code {
				_, _, _, ok := literalStore(code[:size])
				assert.False(t, ok)
			}
			address, value, rest, ok := literalStore(append(code, 0x60))
			assert.True(t, ok)
			assert.Equal(t, want, address)
			assert.Equal(t, byte(0xab), value)
			assert.Equal(t, []byte{0x60}, rest)
		}
	}
}

func TestCallbackStateStaysInItsBankView(t *testing.T) {
	pointer := callbackPointer{
		low:  0x19,
		high: 0x1a,
	}
	ar := &Arch6502{
		callbackUses: set.New[callbackPointer](),
		callbackData: set.New[callbackPointer](),
		callbackStores: map[callbackPointer][]callbackTarget{
			pointer: {{address: 0xe100, from: 0xe008}},
		},
		callbackSources: map[callbackTarget][]callbackPointer{
			{address: 0xe100, from: 0xe008}: {pointer},
		},
	}
	ar.callbackUses.Add(pointer)
	ar.callbackData.Add(pointer)
	next := ar.NewTrace()
	assert.Empty(t, next.callbackUses)
	assert.Empty(t, next.callbackStores)
	assert.Empty(t, next.callbackData)
	assert.Empty(t, next.callbackSources)
}

func TestLiteralStoreRejectsOtherSources(t *testing.T) {
	for _, code := range [][]byte{
		{0xa5, 0, 0x85, 0x19},
		{0xa9, 0, 0x86, 0x19},
		{0xa2, 0, 0x84, 0x19},
		{0xa0, 0, 0x85, 0x19},
		{0xa9, 0, 0x95, 0x19},
		{0xa9, 0, 0x99, 0x19, 0x60},
	} {
		_, _, _, ok := literalStore(code)
		assert.False(t, ok)
	}
}

func TestStackedCallKeepsPointer(t *testing.T) {
	for _, pointer := range []uint16{0, 0xff, 0x219, 0x819, 0x8ff, 0x6019, 0x60ff, 0xe100} {
		assert.True(t, stackedCallKeepsPointer([]byte{0x6c, byte(pointer), byte(pointer >> 8)}))
	}
	for _, pointer := range []uint16{0x100, 0x1ff, 0x919, 0x9ff, 0x1919} {
		assert.False(t, stackedCallKeepsPointer([]byte{0x6c, byte(pointer), byte(pointer >> 8)}))
	}
	assert.False(t, stackedCallKeepsPointer([]byte{0x6c, 0}))
	assert.False(t, stackedCallKeepsPointer([]byte{0x4c, 0, 0}))
}
