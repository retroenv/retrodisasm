package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMHelperKinds(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		want ramHelperKind
	}{
		{
			name: "bank store",
			code: []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60},
			want: bankInputHelper,
		},
		{
			name: "pointer advance with carry",
			code: []byte{0x98, 0x18, 0x65, 0x79, 0x85, 0x79, 0x90, 2, 0xe6, 0x7a, 0x60},
			want: wordInputHelper,
		},
		{
			name: "word increment",
			code: []byte{0xe6, 0x1f, 0xd0, 2, 0xe6, 0x20, 0x60},
			want: wordInputHelper,
		},
		{
			name: "word decrement",
			code: []byte{0xa5, 0x1f, 0xd0, 2, 0xc6, 0x20, 0xc6, 0x1f, 0x60},
			want: wordInputHelper,
		},
		{
			name: "single counter",
			code: []byte{0xe6, 0x1f, 0x60},
		},
		{
			name: "single byte arithmetic",
			code: []byte{0x18, 0x65, 0x10, 0x85, 0x11, 0x60},
		},
		{
			name: "branch before bank store",
			code: []byte{0xd0, 0, 0x8d, 0, 0xa0, 0x60},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := inlineReaderCartridge(0xe000, nil)
			copy(cart.PRG[0xe400:], test.code)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Equal(t, test.want, ex.ramInputKind(callEntry{
				state: mem.PowerOn(),
				pc:    0xe400,
			}))
		})
	}
}
