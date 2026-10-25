package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCounterLoopKeepsUnmodifiedCallerPointer(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		want bool
	}{
		{
			name: "X counter",
			code: []byte{0xa2, 3, 0x20, 0, 0xe3, 0x95, 0x9b, 0xca, 0x10, 0xf8, 0x60},
			want: true,
		},
		{
			name: "Y counter",
			code: []byte{0xa0, 3, 0x20, 0, 0xe3, 0x99, 0x9b, 0, 0x88, 0x10, 0xf7, 0x60},
			want: true,
		},
		{
			name: "all zero page overwritten",
			code: []byte{0xa2, 0, 0x20, 0, 0xe3, 0x95, 0x9b, 0xca, 0xd0, 0xf8, 0x60},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := counterLoopCartridge(test.code)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.Equal(t, test.want, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		})
	}
}

func counterLoopCartridge(code []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x20, 0xa9, 0xe2, 0x85, 0x21,
		0x20, 0, 0xe1, 0x6c, 0x20, 0,
	})
	copy(cart.PRG[0xe100:], code)
	copy(cart.PRG[0xe200:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xe300:], []byte{0xa9, 0x77, 0x60})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}

func TestCounterPathStaysInItsCallFrame(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, counterLoopCartridge([]byte{0x60}))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.summaries = []*callSummary{
		{
			entry: 0xe100,
			exits: make(map[functionExit]registers),
			callers: []returnSite{
				{
					context: rootContext,
					state:   mem.PowerOn(),
					pc:      0xe200,
					path:    7,
				},
			},
		},
	}
	path := ex.localLoopPath(600, 0)
	ex.ret(flowLocation{
		context: 0,
		state:   mem.PowerOn(),
		pc:      0xe109,
		path:    path,
	}, registers{})
	assert.Len(t, ex.pending, 1)
	assert.Equal(t, branchPath(7), ex.pending[0].location.path)
}
