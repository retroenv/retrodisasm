package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

func TestSteppedPointerTableSources(t *testing.T) {
	for _, highFirst := range []bool{false, true} {
		for _, step := range []byte{0xe8, 0xca} {
			test := stepDispatchTest{
				load:      0xbd,
				store:     0x85,
				step:      step,
				firstHigh: highFirst,
			}
			body := stepDispatchBody(test)
			code := body[:len(body)-3]
			low, high, delta, ok := steppedPointerTableSources(code, 0x40)
			assert.True(t, ok)
			wantLow := uint16(0xe200)
			wantHigh := uint16(0xe201)
			if highFirst != (step == 0xca) {
				wantLow, wantHigh = wantHigh, wantLow
			}
			assert.Equal(t, wantLow, low)
			assert.Equal(t, wantHigh, high)
			if step == 0xe8 {
				assert.Equal(t, int8(1), delta)
			} else {
				assert.Equal(t, int8(-1), delta)
			}
			_, _, ok = pointerTableSources(code, 0x40)
			assert.False(t, ok)
		}
	}
}

func TestSteppedPointerTableRejectsInvalidCode(t *testing.T) {
	for _, code := range [][]byte{
		nil,
		{0xbd, 0, 0xe2, 0x85, 0x40},
		{0xbd, 0, 0xe2, 0x85, 0x40, 0xe8},
		{0xbd, 0, 0xe2, 0x85, 0x40, 0xc8, 0xbd, 0, 0xe2, 0x85, 0x41},
		{0xbd, 0, 0xe2, 0x85, 0x40, 0xe8, 0xb9, 0, 0xe2, 0x85, 0x41},
		{0xbd, 0, 0xe2, 0x85, 0x40, 0xe8, 0xbd, 1, 0xe2, 0x85, 0x41},
		{0xbd, 0, 0xe2, 0x85, 0x40, 0xe8, 0xbd, 0, 0xe2, 0x85, 0x40},
		{0xbd, 0xff, 0xff, 0x85, 0x40, 0xe8, 0xbd, 0xff, 0xff, 0x85, 0x41},
		{0xbd, 0, 0xe2, 0x85, 0x40, 0xe8, 0xbd, 0, 0xe2, 0x85, 0x41, 0xea},
	} {
		_, _, _, ok := steppedPointerTableSources(code, 0x40)
		assert.False(t, ok, "%X", code)
	}
}

func TestSteppedPointerTableUsesPointerPageWrap(t *testing.T) {
	code := []byte{0xbd, 0, 0xe2, 0x8d, 0xff, 1, 0xe8, 0xbd, 0, 0xe2, 0x8d, 0, 1}
	low, high, step, ok := steppedPointerTableSources(code, 0x1ff)
	assert.True(t, ok)
	assert.Equal(t, uint16(0xe200), low)
	assert.Equal(t, uint16(0xe201), high)
	assert.Equal(t, int8(1), step)
	code[len(code)-1] = 2
	low, high, step, ok = steppedPointerTableSources(code, 0x1ff)
	assert.False(t, ok)
	assert.Equal(t, uint16(0), low)
	assert.Equal(t, uint16(0), high)
	assert.Equal(t, int8(0), step)
}

func TestSteppedDispatchJoinsEntryIndexes(t *testing.T) {
	table := splitDispatch{
		load:      0xbd,
		start:     0xe100,
		indexStep: 1,
	}
	loc := flowLocation{
		context: 3,
		pc:      table.start,
	}
	ex := &mappingExplorer{
		seen: make(map[flowLocation]registers),
	}
	ex.seen[loc] = registers{
		x: fullyKnown(2),
	}
	loc.branch = true
	ex.seen[loc] = registers{
		x: fullyKnown(6),
	}
	assert.Equal(t, joinKnown(fullyKnown(2), fullyKnown(6)), ex.splitDispatchIndex(loc, table, registers{}))
	ex.seen[loc] = registers{
		x: fullyKnown(7),
	}
	// The joined index 2 or 7 keeps bit 1 and the high bits, but not bit 0.
	assert.Equal(t, knownByte{
		value: 2,
		mask:  0xfa,
	}, ex.splitDispatchIndex(loc, table, registers{}))
}

func TestSteppedTableIndexParity(t *testing.T) {
	oddOffset := knownByte{
		value: 1,
		mask:  1,
	}
	unknownLowBit := knownByte{
		value: 4,
		mask:  0xfe,
	}
	for _, test := range []struct {
		index knownByte
		step  int8
		want  knownByte
	}{
		{index: fullyKnown(6), step: 1, want: fullyKnown(6)},
		{index: fullyKnown(7), step: -1, want: fullyKnown(6)},
		{index: fullyKnown(7), step: 1, want: oddOffset},
		{index: fullyKnown(6), step: -1, want: oddOffset},
		{index: unknownLowBit, step: -1, want: unknownLowBit},
		{index: knownByte{}, step: 1, want: knownByte{}},
	} {
		assert.Equal(t, test.want, steppedTableIndex(test.index, test.step), "%v %d", test.index, test.step)
	}
}

// TestSteppedDispatchRequiresIndexParity checks a known index that selects
// words at odd offsets. TestSteppedDispatchUsesOnlyValidAlignment checks an
// unknown index.
func TestSteppedDispatchRequiresIndexParity(t *testing.T) {
	for _, step := range []byte{0xe8, 0xca} {
		test := stepDispatchTest{
			load:     0xbd,
			store:    0x85,
			transfer: 0xaa,
			step:     step,
		}
		cart := stepDispatchCartridge(test)
		reset := []byte{0xad, 0x16, 0x40, 0x0a}
		if step == 0xe8 {
			reset = append(reset, 0x09, 1)
		}
		reset = append(reset, 0xaa, 0x20, 0, 0xe1, 0x60)
		copy(cart.PRG[0xe000:], reset)
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.False(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe300))
		assert.False(t, markedEntry(mem, ex, anyStepDispatchMapping, 0xe320))
	}
}

func TestSteppedDispatchUsesFinalIndex(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9, 0xbe, 0xbc} {
		for _, step := range []int8{-1, 1} {
			table := splitDispatch{
				load:      load,
				indexStep: step,
				lowRAM:    0x40,
				highRAM:   0x41,
			}
			entry := splitDispatchEntry{
				low:  0x23,
				high: 0xe4,
			}
			regs := table.registers(registers{}, 254, entry)
			want := byte(254)
			if step > 0 {
				want++
			}
			assert.Equal(t, fullyKnown(want), tableLoadIndex(regs, table.load))
			assert.Equal(t, fullyKnown(0x23), regs.nz)
		}
	}
}

func TestSteppedDispatchStopsAtReachedInstruction(t *testing.T) {
	loc := flowLocation{
		context: 1,
	}
	other := flowLocation{
		context: 2,
	}
	ex := &mappingExplorer{
		seen: make(map[flowLocation]registers),
	}
	other.pc = 0xe202
	ex.seen[other] = registers{}
	loc.pc = 0xe204
	ex.seen[loc] = registers{}
	assert.Equal(t, 0xe204, ex.steppedDispatchLimit(loc, 0xe200, 0xe300))
	assert.Equal(t, 0xe204, ex.steppedDispatchLimit(loc, 0xe204, 0xe300))
	assert.Equal(t, 0xe300, ex.steppedDispatchLimit(loc, 0xe205, 0xe300))
}
