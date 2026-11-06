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
	table := splitDispatch{
		table: splitJumpTable{
			low:  0xe400,
			high: 0xe401,
		},
	}
	for index := range 256 {
		path := ex.dataPointerPath(loc, table.table.low+uint16(index), table.table.high+uint16(index))
		assert.False(t, paths.Contains(path))
		assert.Equal(t, path, ex.dataPointerPath(loc, table.table.low+uint16(index), table.table.high+uint16(index)))
		_, local := ex.localLoopPaths[path]
		assert.False(t, local)
		paths.Add(path)
	}
	assert.Len(t, ex.dataPointerPaths, 1)
	assert.Equal(t, loopPathSpan, ex.nextLoopPath)

	loc.pc = 0x2000
	assert.Equal(t, loc.path, ex.dataPointerPath(loc, table.table.low, table.table.high))
	ex.nextLoopPath = ^branchPath(0) - 1
	loc.pc = 0xe020
	assert.Equal(t, loc.path, ex.dataPointerPath(loc, table.table.low, table.table.high))
}

func TestDataPointerChoiceKeepsAnalysisInputsSeparate(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, tableDataPointerCart(0xbd, false, false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	loc := flowLocation{
		state: mem.PowerOn(),
		pc:    0xe010,
	}
	table := splitDispatch{
		table: splitJumpTable{
			low:  0xe400,
			high: 0xe401,
		},
	}
	paths := set.New[branchPath]()
	for context := range 32 {
		loc.context = context
		path := ex.dataPointerPath(loc, table.table.low, table.table.high)
		assert.False(t, paths.Contains(path))
		assert.Equal(t, path, ex.dataPointerPath(loc, table.table.low, table.table.high))
		paths.Add(path)
	}
}

func TestDataPointerPagesKeepBytePairsSeparate(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, tableDataPointerCart(0xbd, false, false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	loc := flowLocation{
		context: rootContext,
		state:   mem.PowerOn(),
		pc:      0xe010,
	}
	paths := set.New[branchPath]()
	for _, pair := range [][2]uint16{
		{0xe400, 0xe401},
		{0xe401, 0xe402},
		{0xe400, 0xe402},
		{0xe4ff, 0xe500},
		{0xe500, 0xe501},
		{0xe4ff, 0xe400},
	} {
		path := ex.dataPointerPath(loc, pair[0], pair[1])
		assert.False(t, paths.Contains(path))
		assert.Equal(t, path, ex.dataPointerPath(loc, pair[0], pair[1]))
		paths.Add(path)
	}
	assert.Len(t, ex.dataPointerPaths, 4)
}

func TestDataPointerChoiceKeepsSourceBanksSeparate(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, tableDataPointerCart(0xbd, false, false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	first, handled := mem.Write(mem.PowerOn(), 0xa000, 0)
	assert.True(t, handled)
	second, handled := mem.Write(first, 0xa000, 1)
	assert.True(t, handled)
	loc := flowLocation{
		context: rootContext,
		state:   first,
		pc:      0xe010,
	}
	table := splitDispatch{
		table: splitJumpTable{
			low:  0x8000,
			high: 0x8001,
		},
	}
	path := ex.dataPointerPath(loc, table.table.low, table.table.high)
	loc.state = second
	assert.NotEqual(t, path, ex.dataPointerPath(loc, table.table.low, table.table.high))
	table.table.low = 0xe400
	table.table.high = 0xe401
	path = ex.dataPointerPath(loc, table.table.low, table.table.high)
	loc.state = first
	assert.Equal(t, path, ex.dataPointerPath(loc, table.table.low, table.table.high))
}

func TestDataPointerChoiceRetiresObsoleteInputs(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, tableDataPointerCart(0xbd, false, false))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.summaries = []*callSummary{
		{},
		{
			obsolete: true,
		},
	}
	paths := make(map[int]branchPath)
	for _, context := range []int{rootContext, 0, 1} {
		loc := flowLocation{
			context: context,
			state:   mem.PowerOn(),
			pc:      0xe010,
		}
		paths[context] = ex.dataPointerPath(loc, 0xe400, 0xe401)
	}
	ex.retireLoopPaths()
	assert.Len(t, ex.dataPointerPaths, 2)
	for _, context := range []int{rootContext, 0} {
		loc := flowLocation{
			context: context,
			state:   mem.PowerOn(),
			pc:      0xe010,
		}
		assert.Equal(t, paths[context], ex.dataPointerPath(loc, 0xe400, 0xe401))
	}
	ex.summaries = append(ex.summaries, &callSummary{})
	loc := flowLocation{
		context: 2,
		state:   mem.PowerOn(),
		pc:      0xe010,
	}
	assert.True(t, ex.dataPointerPath(loc, 0xe400, 0xe401) > paths[1])
}

// TestTableDataPointerReadAfterBranch checks a data read that follows a
// forward branch after the pointer stores. An indirect jump must use the
// read words.
func TestTableDataPointerReadAfterBranch(t *testing.T) {
	for _, test := range []struct {
		name string
		end  byte
		want bool
	}{
		{name: "jump through the data", end: 0x6c, want: true},
		{name: "no jump through the data", end: 0x60},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := tableDataPointerCart(0xbd, false, false)
			copy(cart.PRG[0xe011:], []byte{
				0xc9, 0xff, 0xd0, 0x01, 0x60, // cmp #$FF, bne +1, rts
				0xa0, 0, 0xb1, 0x10, 0x85, 0x20, // ldy #0, lda ($10),Y, sta $20
				0xc8, 0xb1, 0x10, 0x85, 0x21, // iny, lda ($10),Y, sta $21
				test.end, 0x20, 0, // jmp ($20) or rts
			})
			_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.Equal(t, test.want, explorationPaths(ex, 0xe018) > 1)
		})
	}
}

// TestOffsetTableAcceptsUnboundedIndex checks a table of words that point
// into the data after the table, in order. The first word gives the end of
// the table, so the index needs no bound check when an indirect jump uses
// the data.
func TestOffsetTableAcceptsUnboundedIndex(t *testing.T) {
	for _, test := range []struct {
		name   string
		table  []uint16
		noJump bool
		want   bool
	}{
		{name: "data after the table", table: []uint16{0xe404, 0xe406}, want: true},
		{name: "no jump through the data", table: []uint16{0xe404, 0xe406}, noJump: true},
		{name: "decreasing words", table: []uint16{0xe406, 0xe40a, 0xe408}},
		{name: "gap after the table", table: []uint16{0xe406, 0xe408}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := tableDataPointerCart(0xbd, false, false)
			copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0x0a, 0xaa, 0xea, 0xea}) // lda $4016, asl, tax
			if test.noJump {
				cart.PRG[0xe01c] = 0x60 // rts in place of jmp ($20)
			}
			for i, target := range test.table {
				copy(cart.PRG[0xe400+2*i:], []byte{byte(target), byte(target >> 8)})
			}
			for i, target := range test.table {
				code := uint16(0xe200 + 0x10*(i%2))
				copy(cart.PRG[target:], []byte{byte(code), byte(code >> 8)})
			}
			_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.Equal(t, test.want, explorationPaths(ex, 0xe013) > 1)
		})
	}
}

// explorationPaths returns the number of branch paths that reach an address.
// Each word of a followed table adds a path.
func explorationPaths(ex *mappingExplorer, pc uint16) int {
	paths := set.New[branchPath]()
	for loc := range ex.seen {
		if loc.pc == pc {
			paths.Add(loc.path)
		}
	}
	return len(paths)
}
