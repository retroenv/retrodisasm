package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInlineReaderResumesAfterTerminatedData(t *testing.T) {
	for _, test := range []struct {
		name    string
		start   uint16
		prefix  []byte
		blocked bool
	}{
		{
			name:  "direct reader",
			start: 0xe000,
		},
		{
			name:  "page carry",
			start: 0xe0fb,
		},
		{
			name:   "nested call before return pulls",
			start:  0xe000,
			prefix: []byte{0x20, 0, 0xe3},
		},
		{
			name:   "tail reader",
			start:  0xe000,
			prefix: []byte{0x4c, 0x10, 0xe2},
		},
		{
			name:    "unknown stack pointer",
			start:   0xe000,
			prefix:  []byte{0x9a},
			blocked: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := inlineReaderCartridge(test.start, test.prefix)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.Equal(t, !test.blocked, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			if test.blocked {
				return
			}
			for loc := range ex.seen {
				assert.False(t, loc.pc >= test.start+3 && loc.pc < test.start+6)
			}
		})
	}
}

func TestConsumedReturnCannotResumeOutsideROM(t *testing.T) {
	for _, target := range []uint16{0, 0x6000, 0xfffa} {
		mem, err := mapper.New(&Arch6502{}, inlineReaderCartridge(0xe000, nil))
		assert.NoError(t, err)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		ex.summaries = []*callSummary{
			{
				entry:    0xe200,
				returnPC: 0xe003,
			},
		}
		assert.True(t, ex.followInlineReturn(flowLocation{
			context: 0,
		}, target, registers{}))
		assert.Empty(t, ex.summaries[0].exits)
	}
}

func TestInlineReaderUsesRAMArithmeticHelper(t *testing.T) {
	cart := inlineReaderCartridge(0xe0fb, nil)
	copy(cart.PRG[0xe212:], []byte{0x20, 0, 0xe4, 0x6c, 0x20, 0})
	copy(cart.PRG[0xe400:], []byte{
		0x98, 0x18, 0x65, 0x20, 0x85, 0x20, 0x90, 2, 0xe6, 0x21, 0x60,
	})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}

func inlineReaderCartridge(start uint16, prefix []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[start:], []byte{
		0x20, 0, 0xe2, 0x02, 0x11, 0xff,
		0xa9, 2, 0x8d, 0, 0xa0, 0x20, 0, 0x80, 0x60,
	})
	copy(cart.PRG[0x4000:], []byte{0xa9, 0x77, 0x60})
	copy(cart.PRG[0xe200:], prefix)
	body := 0xe200 + len(prefix)
	if len(prefix) != 0 && prefix[0] == 0x4c {
		body = 0xe210
	}

	copy(cart.PRG[body:], []byte{
		0x68, 0x85, 0x20, 0x68, 0x85, 0x21, 0xa0, 1,
		0xb1, 0x20, 0xc9, 0xff, 0xf0, 3, 0xc8, 0xd0, 0xf7,
		0xc8, 0x98, 0x18, 0x65, 0x20, 0x85, 0x20,
		0xa5, 0x21, 0x69, 0, 0x85, 0x21, 0x6c, 0x20, 0,
	})
	cart.PRG[0xe300] = 0x60
	copy(cart.PRG[0xfffc:], []byte{byte(start), byte(start >> 8)})

	return cart
}
