package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type inlineReadProbeCase struct {
	name   string
	before []byte
	after  []byte
	want   bool
}

func TestCodeProbeStopsAtReturnAddressReader(t *testing.T) {
	checkInlineReaderProbes(t, []inlineReadProbeCase{
		{
			name:  "direct reader",
			after: []byte{0xa0, 1, 0xb1, 0x20},
			want:  true,
		},
		{
			name:   "saved argument",
			before: []byte{0x85, 0x40},
			after:  []byte{0xa0, 1, 0xb1, 0x20},
			want:   true,
		},
		{
			name: "conditional carry adjustment",
			after: []byte{0xa8, 0xa5, 0x20, 0x18, 0x69, 2, 0xaa, 0x90, 1, 0xc8,
				0x98, 0x48, 0x8a, 0x48, 0xa0, 2, 0xb1, 0x20},
			want: true,
		},
		{
			name:  "both paths keep a positive index",
			after: []byte{0xa0, 1, 0xd0, 1, 0xc8, 0xb1, 0x20},
			want:  true,
		},
		{
			name:  "transferred index",
			after: []byte{0xa9, 2, 0xa8, 0xb1, 0x20},
			want:  true,
		},
	})
}

func TestCodeProbeRejectsUnprovenInlineReaders(t *testing.T) {
	checkInlineReaderProbes(t, []inlineReadProbeCase{
		{
			name:  "zero index reads the call operand",
			after: []byte{0xa0, 0, 0xb1, 0x20},
		},
		{
			name:  "unknown index",
			after: []byte{0xb1, 0x20},
		},
		{
			name:  "index becomes unknown",
			after: []byte{0xa0, 1, 0xa5, 0x40, 0xa8, 0xb1, 0x20},
		},
		{
			name:  "another pointer",
			after: []byte{0xa0, 1, 0xb1, 0x22},
		},
		{
			name:  "pointer changed",
			after: []byte{0xe6, 0x20, 0xa0, 1, 0xb1, 0x20},
		},
		{
			name:  "bank changed",
			after: []byte{0x8d, 0, 0xa0, 0xa0, 1, 0xb1, 0x20},
		},
		{
			name:  "branch before read",
			after: []byte{0xd0, 2, 0xa0, 1, 0xb1, 0x20},
		},
		{
			name:  "one path returns without a read",
			after: []byte{0xa0, 1, 0xd0, 1, 0x60, 0xb1, 0x20},
		},
		{
			name:  "one path changes the pointer",
			after: []byte{0xa0, 1, 0xd0, 2, 0xe6, 0x20, 0xb1, 0x20},
		},
		{
			name:  "branch can loop",
			after: []byte{0xa0, 1, 0xd0, 0xfe, 0xb1, 0x20},
		},
		{
			name:  "nested call before read",
			after: []byte{0x20, 0, 0xe2, 0xa0, 1, 0xb1, 0x20},
		},
		{
			name:   "local stack values",
			before: []byte{0x48, 0x48},
			after:  []byte{0xa0, 1, 0xb1, 0x20},
		},
		{
			name:  "size limit",
			after: append(bytes.Repeat([]byte{0xea}, jumpEngineMaxContextSize), 0xa0, 1, 0xb1, 0x20),
		},
	})
}

func TestGuessedReturnKeepsInlineReaderContinuation(t *testing.T) {
	cart := inlineReaderCartridge(0xe0fb, nil)
	copy(cart.PRG[0xe0f8:], []byte{0x20, 0, 0xe3})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.returnTo(returnSite{
		context: rootContext,
		state:   mem.PowerOn(),
		pc:      0xe0fb,
	}, functionExit{
		state:       mem.PowerOn(),
		speculative: true,
	}, registers{})
	assert.Len(t, ex.pending, 1)
	assert.True(t, ex.pending[0].location.speculative)
}

func TestInlineReaderChecksTheReturnPointer(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		want bool
	}{
		{
			name: "zero page wrap",
			code: []byte{0x68, 0x85, 0xff, 0x68, 0x85, 0, 0xa0, 1, 0xb1, 0xff},
			want: true,
		},
		{
			name: "unrelated high byte",
			code: []byte{0x68, 0x85, 0x20, 0x68, 0x85, 0x22, 0xa0, 1, 0xb1, 0x20},
		},
		{
			name: "one return byte",
			code: []byte{0x68, 0x85, 0x20, 0xa0, 1, 0xb1, 0x20},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe100:], test.code)
			copy(cart.PRG[0xfffd:], test.code)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Equal(t, test.want, ex.readsReturnAddressData(mem.PowerOn(), 0xe100))
			assert.False(t, ex.readsReturnAddressData(mem.PowerOn(), 0xfffd))
		})
	}
}

func TestPlausibleReaderAfterCallUsesFixedBank(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		target := uint16(0xe100)
		physical := 0xe100
		if !fixed {
			target = 0x8100
			physical = 0x100
		}
		copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe2, 0x20, byte(target), byte(target >> 8), 0x02})
		copy(cart.PRG[physical:], []byte{0x68, 0x85, 0x20, 0x68, 0x85, 0x21, 0xa0, 1, 0xb1, 0x20})
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		state, _ := mem.Write(mem.PowerOn(), 0xa000, 0)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		assert.Equal(t, fixed, ex.plausibleCode(state, 0xe000))
	}
}

func checkInlineReaderProbes(t *testing.T, cases []inlineReadProbeCase) {
	t.Helper()
	prefix := []byte{0x68, 0x85, 0x20, 0x68, 0x85, 0x21}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			helper := append(bytes.Clone(test.before), prefix...)
			helper = append(helper, test.after...)
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x02})
			copy(cart.PRG[0xe100:], helper)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Equal(t, test.want, ex.plausibleCode(mem.PowerOn(), 0xe000))
		})
	}
}
