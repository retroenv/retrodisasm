package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestGuessedDataPointerDoesNotScanTables(t *testing.T) {
	cart := tableDataPointerCart(0xbd, false, false)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.enqueue(flowLocation{
		context:     rootContext,
		state:       mem.PowerOn(),
		pc:          0xe000,
		speculative: true,
	}, registers{})
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestTableDataPointerRequiresBoundedIndex(t *testing.T) {
	cart := tableDataPointerCart(0xbd, false, false)
	copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0x0a, 0xaa, 0xea, 0xea})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestTableDataPointerStopsAtInvalidWord(t *testing.T) {
	for _, target := range []uint16{0, 0x6000, 0xfffa} {
		t.Run(fmt.Sprintf("%04X", target), func(t *testing.T) {
			cart := tableDataPointerCart(0xbd, false, false)
			copy(cart.PRG[0xe400:], []byte{byte(target), byte(target >> 8)})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
		})
	}
}

func TestTableDataPointerStoreOrderAndMirrors(t *testing.T) {
	for _, pointer := range []uint16{0x10, 0xff, 0x810} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%04X/%t", pointer, reverse), func(t *testing.T) {
				cart := tableDataPointerCart(0xbd, false, false)
				low := pointer
				high := pointer&0xff00 | uint16(byte(pointer+1))
				first := byte(0)
				second := byte(1)
				if reverse {
					low, high = high, low
					first, second = second, first
				}
				body := []byte{
					0xbd, first, 0xe4, 0x8d, byte(low), byte(low >> 8),
					0xbd, second, 0xe4, 0x8d, byte(high), byte(high >> 8),
					0xa0, 0, 0xb1, byte(pointer), 0x85, 0x20, 0xc8,
					0xb1, byte(pointer), 0x85, 0x21, 0x6c, 0x20, 0,
				}
				copy(cart.PRG[0xe007:], body)
				mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
				assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
				assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
			})
		}
	}
}

func TestTablePointerDataRead(t *testing.T) {
	cart := tableDataPointerCart(0xbd, false, false)
	for _, test := range []struct {
		code []byte
		want bool
	}{
		{code: []byte{0xb1, 0x10}, want: true},
		{code: []byte{0xa0, 0, 0xb1, 0x10}, want: true},
		{code: []byte{0xb1, 0x12}},
		{code: []byte{0x91, 0x10}},
		{code: []byte{0x85, 0x12, 0xb1, 0x10}},
		{code: []byte{0xd0, 0, 0xb1, 0x10}},
		{code: []byte{0x20, 0, 0xe2, 0xb1, 0x10}},
		{code: []byte{0x60, 0xb1, 0x10}},
		{code: []byte{0x02, 0xb1, 0x10}},
		{code: []byte{0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xea, 0xb1, 0x10}},
	} {
		t.Run(fmt.Sprintf("%X", test.code), func(t *testing.T) {
			copy(cart.PRG[0xe180:], test.code)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			loc := flowLocation{
				state: mem.PowerOn(),
				pc:    0xe180,
			}
			table := splitDispatch{
				lowRAM:  0x10,
				highRAM: 0x11,
			}
			assert.Equal(t, test.want, ex.tablePointerDataRead(loc, table))
		})
	}
}

func TestDataPointerPathsKeepAllIndexes(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, tableDataPointerCart(0xbd, false, false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	loc := flowLocation{
		context: rootContext,
		state:   mem.PowerOn(),
		pc:      0xe010,
		path:    7,
	}
	paths := set.New[branchPath]()
	for index := range 256 {
		path := ex.dataPointerPath(loc, byte(index))
		assert.False(t, paths.Contains(path))
		assert.Equal(t, path, ex.dataPointerPath(loc, byte(index)))
		_, local := ex.localLoopPaths[path]
		assert.False(t, local)
		paths.Add(path)
	}

	loc.pc = 0x2000
	assert.Equal(t, loc.path, ex.dataPointerPath(loc, 0))
	ex.nextLoopPath = ^branchPath(0) - 1
	loc.pc = 0xe020
	assert.Equal(t, loc.path, ex.dataPointerPath(loc, 0))
}
