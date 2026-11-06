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

// TestInlineReaderKeepsPointerThroughHelpers checks a reader that keeps the
// pulled return address in a RAM pointer while it calls helpers. A decoder
// helper writes zero-page bytes with an index in a counted loop. The loop
// counter must stay known, so that the writes cannot change the pointer. The
// counter must also stay known when an outer loop enters the counted loop
// again. A reader can also load its bytes in a helper. Each read position
// then keeps a separate path, so that the pointer stays known in the loop.
func TestInlineReaderKeepsPointerThroughHelpers(t *testing.T) {
	for _, test := range []struct {
		name string
		body []byte
	}{
		{
			name: "decoder with indexed zero-page writes",
			body: []byte{
				0x68, 0x85, 0x20, 0x68, 0x85, 0x21, // pull the return address into $20/$21
				0x20, 0x00, 0xe5, // jsr decoder
				0xa0, 1, 0xb1, 0x20, 0xc9, 0xff, 0xf0, 3, 0xc8, 0xd0, 0xf7,
				0xc8, 0x98, 0x18, 0x65, 0x20, 0x85, 0x20,
				0xa5, 0x21, 0x69, 0, 0x85, 0x21, 0x6c, 0x20, 0,
			},
		},
		{
			name: "reader that loads bytes in a helper",
			body: []byte{
				0x68, 0x85, 0x20, 0x68, 0x85, 0x21, // pull the return address into $20/$21
				0x20, 0x04, 0xe6, // jsr increment
				0x20, 0x00, 0xe6, // loop: jsr read
				0xaa,       // tax
				0x30, 0x03, // bmi done
				0x4c, 0x09, 0xe2, // jmp loop
				0x6c, 0x20, 0x00, // done: jmp ($20)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := inlineReaderCartridge(0xe000, nil)
			copy(cart.PRG[0xe200:], test.body)
			// The decoder writes $11-$14 in an inner loop. The outer loop
			// enters the inner loop again with the start value of the counter.
			// The status register supplies unknown loop conditions.
			copy(cart.PRG[0xe500:], []byte{
				0xad, 0x02, 0x20, // lda $2002
				0x85, 0x02, // sta $02
				0x85, 0x03, // sta $03
				0xa2, 4, // outer: ldx #4
				0x95, 0x10, // inner: sta $10,X
				0xca,    // dex
				0xf0, 4, // beq next
				0x06, 0x02, // asl $02
				0x10, 0xf7, // bpl inner
				0xc6, 0x03, // next: dec $03
				0xd0, 0xf1, // bne outer
				0x60, // rts
			})
			copy(cart.PRG[0xe600:], []byte{
				0xa0, 0, 0xb1, 0x20, // read: ldy #0, lda ($20),Y
				0xe6, 0x20, 0xd0, 2, 0xe6, 0x21, // increment: inc $20, bne, inc $21
				0x60, // rts
			})

			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			// Each state at the indirect jump of the reader must keep the
			// pointer.
			jump := 0xe200 + uint16(len(test.body)) - 3
			states := 0
			for loc, regs := range ex.seen {
				if loc.pc != jump {
					continue
				}
				states++
				assert.True(t, regs.ram.read(0x20).known())
				assert.True(t, regs.ram.read(0x21).known())
			}
			assert.NotEqual(t, 0, states)
		})
	}
}
