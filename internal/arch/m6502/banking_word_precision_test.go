package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

// Each caller needs its own pointer result after the RAM variant limit.
func TestWordHelperKeepsMultipleCallerPointers(t *testing.T) {
	for _, base := range []uint16{0x20, 0x210, 0x6010} {
		t.Run(fmt.Sprintf("%04X", base), func(t *testing.T) {
			cart := ramInterruptTestCart(0, []byte{0x60})
			copy(cart.PRG[0xe100:], []byte{
				0x98, 0x18, 0x6d, byte(base), byte(base >> 8),
				0x8d, byte(base), byte(base >> 8), 0x90, 3,
				0xee, byte(base + 1), byte((base + 1) >> 8), 0x60,
			})
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			for i, initial := range []uint16{0x1234, 0x12ff, 0x13fe, 0x1400, 0xffff} {
				pc := uint16(0xe200 + i*0x100)
				cart.PRG[pc] = 0x60
				regs := registers{y: fullyKnown(3)}
				address, _ := mem.RAM(mem.PowerOn(), base)
				regs.ram.write(address, fullyKnown(byte(initial)))
				regs.ram.write(address+1, fullyKnown(byte(initial>>8)))
				ex.callFrom(0xe100, returnSite{
					context:   rootContext,
					pc:        pc,
					state:     mem.PowerOn(),
					registers: regs,
				})
				assert.NoError(t, ex.explore(t.Context()))
				found := false
				for loc, returned := range ex.seen {
					if loc.context != rootContext || loc.pc != pc {
						continue
					}
					found = true
					want := initial + 3
					assert.Equal(t, fullyKnown(byte(want)), returned.ram.read(address))
					assert.Equal(t, fullyKnown(byte(want>>8)), returned.ram.read(address+1))
				}
				assert.True(t, found)
			}
		})
	}
}

// Repeated readers share the arithmetic helper, but not their saved return address.
func TestInlineReaderKeepsMultipleArithmeticReturns(t *testing.T) {
	const first = 0xe000
	const stride = 0x10
	const count = 5
	cart := inlineReaderCartridge(first, nil)
	copy(cart.PRG[0xe212:], []byte{0x20, 0, 0xe4, 0x6c, 0x20, 0})
	copy(cart.PRG[0xe400:], []byte{
		0x98, 0x18, 0x65, 0x20, 0x85, 0x20, 0x90, 2, 0xe6, 0x21, 0x60,
	})
	for i := range count {
		start := first + i*stride
		next := start + stride
		copy(cart.PRG[start:], []byte{
			0x20, 0, 0xe2, 0x02, 0x11, 0xff,
			0xa9, byte(i), 0x85, 0x40,
			0x4c, byte(next), byte(next >> 8),
		})
	}
	cart.PRG[first+(count-1)*stride+10] = 0x60
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	for i := range count {
		start := uint16(first + i*stride)
		found := false
		for loc := range ex.seen {
			found = found || loc.pc == start+6
			assert.False(t, loc.pc >= start+3 && loc.pc < start+6)
		}
		assert.True(t, found)
	}
}
