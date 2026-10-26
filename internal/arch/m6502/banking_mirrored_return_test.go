package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type mirroredReturnCase struct {
	tail  []byte
	other []byte
	want  int
}

func TestBankSwitchKeepsMirroredReturnCode(t *testing.T) {
	for _, call := range []bool{false, true} {
		cart := mirroredReturnCart(call, []byte{0xa4, 0x55, 0x68, 0x85, 0x22, 0x60})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		state, handled := mem.Write(mem.PowerOn(), 0x9000, 0)
		assert.True(t, handled)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		ex.enqueue(flowLocation{
			context: rootContext,
			state:   state,
			pc:      0x8000,
		}, registers{
			a: fullyKnown(1),
		})
		assert.NoError(t, ex.explore(t.Context()))
		assert.True(t, markedEntry(mem, ex, lowerBank(0x8000), 0x8003))
		assert.True(t, markedEntry(mem, ex, lowerBank(0), 0x8003), "call %t", call)
		assert.True(t, markedEntry(mem, ex, lowerBank(0), 0x8008), "call %t", call)
	}
}

func TestMirroredReturnRequiresCompleteMatchingTail(t *testing.T) {
	for _, test := range mirroredReturnCases() {
		cart := mirroredReturnCart(false, test.tail)
		if test.other != nil {
			copy(cart.PRG[0x8003:], test.other)
		}
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		before, handled := mem.Write(mem.PowerOn(), 0x9000, 0)
		assert.True(t, handled)
		after, handled := mem.Write(before, 0x9000, 1)
		assert.True(t, handled)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		assert.Len(t, ex.mirroredReturnTail(before, after, 0x8003), test.want)
	}
}

func mirroredReturnCases() []mirroredReturnCase {
	return []mirroredReturnCase{
		{
			tail: []byte{0x60},
			want: 1,
		},
		{
			tail: []byte{0x40},
			want: 1,
		},
		{
			tail: []byte{0xa4, 0x55, 0x68, 0x85, 0x22, 0x60},
			want: 4,
		},
		{
			tail:  []byte{0xa4, 0x55, 0x60},
			other: []byte{0xa4, 0x56, 0x60},
		},
		{
			tail: []byte{0xa9, 0},
		},
		{
			tail: []byte{0xd0, 0, 0x60},
		},
		{
			tail: []byte{0x20, 0, 0xe1, 0x60},
		},
		{
			tail: []byte{0x4c, 0, 0xe1, 0x60},
		},
		{
			tail: []byte{0x02, 0x60},
		},
		{
			tail: []byte{0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xea,
				0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0x60},
		},
	}
}

func mirroredReturnCart(call bool, tail []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 7,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 2 {
		base := bank * 0x8000
		cart.PRG[base+0x1000] = 0xff
		copy(cart.PRG[base:], []byte{0x8d, 0, 0x90})
		copy(cart.PRG[base+3:], tail)
		if call {
			copy(cart.PRG[base:], []byte{0x20, 0, 0xe1})
			copy(cart.PRG[base+0x6100:], []byte{0xa9, 1, 0x8d, 0, 0x90, 0x60})
		}
	}

	return cart
}
