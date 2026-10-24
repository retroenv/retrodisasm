package mapper

import (
	"slices"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestMMC1RegisterModes(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 1,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	state := mem.Snapshot()
	state = writeSerial(t, mem, state, 0xe000, 2)
	assertMapping(t, mem.NewTrace(state), [4]int{0x8000, 0xa000, 0xc000, 0xe000})
	state = writeSerial(t, mem, state, 0x8000, 8)
	assertMapping(t, mem.NewTrace(state), [4]int{0, 0x2000, 0x8000, 0xa000})
	state = writeSerial(t, mem, state, 0x8000, 0)
	assertMapping(t, mem.NewTrace(state), [4]int{0x8000, 0xa000, 0xc000, 0xe000})
	state, _ = mem.Write(state, 0xe000, 1)
	assert.NotEqual(t, mem.Snapshot(), state)
	state, _ = mem.Write(state, 0x8000, 0x80)
	assert.Equal(t, byte(0), state.registers[mmc1Count])
	assertMapping(t, mem.NewTrace(state), [4]int{0x8000, 0xa000, 0xc000, 0xe000})
	assertMapping(t, mem, [4]int{0, 0x2000, 0xc000, 0xe000})
}

func TestMMC1SerialLatchUsesFifthWriteAddress(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 1,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	state := mem.Snapshot()
	for i := range 5 {
		address := uint16(0x8000)
		if i == 4 {
			address = 0xffff
		}
		state, _ = mem.Write(state, address, (3>>i)&1)
		if i < 4 {
			assert.Equal(t, mem.Mapping(mem.Snapshot()), mem.Mapping(state))
		}
	}
	assertMapping(t, mem.NewTrace(state), [4]int{0xc000, 0xe000, 0xc000, 0xe000})
}

func TestMMC3IndependentWindows(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	state := mem.Snapshot()
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 3}, {0x8000, 7}, {0x8001, 4}} {
		var handled bool
		state, handled = mem.Write(state, write[0], byte(write[1]))
		assert.True(t, handled)
	}
	assertMapping(t, mem.NewTrace(state), [4]int{0x6000, 0x8000, 0xc000, 0xe000})
	state, _ = mem.Write(state, 0x9ffe, 0x46)
	assertMapping(t, mem.NewTrace(state), [4]int{0xc000, 0x8000, 0x6000, 0xe000})
	state, _ = mem.Write(state, 0x9fff, 0xff)
	assertMapping(t, mem.NewTrace(state), [4]int{0xc000, 0x8000, 0xe000, 0xe000})
	unchanged, handled := mem.Write(state, 0x6000, 0)
	assert.False(t, handled)
	assert.Equal(t, state, unchanged)
	assertMapping(t, mem, [4]int{0, 0x2000, 0xc000, 0xe000})
}

func TestMappingViewsHaveStablePhysicalStorage(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	state, _ := mem.Write(mem.Snapshot(), 0x8000, 0x46)
	next := mem.NewTrace(state)
	assert.Equal(t, mem.banks[0].storage, next.banks[0].storage)
	assert.Equal(t, uint16(0x8000), next.banks[0].baseAddress)
	assert.Equal(t, uint16(0xc000), next.banks[6].baseAddress)
	assert.Equal(t, uint16(0xc000), next.mapped[6].bank.baseAddress)
	assert.Equal(t, 0, next.mapped[6].bank.id)
	assert.False(t, next.mapped[6].bank.hasVectors)
	assert.True(t, next.mapped[7].bank.hasVectors)
	assert.True(t, mem.OffsetInfo(0x8000) != next.OffsetInfo(0xc000))
	assert.Equal(t, 16, mem.StateCount())
	count := 0
	for range mem.Seeds() {
		count++
		break
	}
	assert.Equal(t, 1, count)
}

func TestMMCRejectsUnmodeledBoardSizes(t *testing.T) {
	for _, id := range []uint16{1, 4} {
		for _, size := range []int{0, 0x4000, 0xc000, 0x100000} {
			_, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
				Mapper: id,
				PRG:    make([]byte, size),
			})
			assert.Error(t, err)
		}
	}
}

func writeSerial(t *testing.T, mem *Mapper, state Snapshot, address uint16, value byte) Snapshot {
	t.Helper()
	for i := range 5 {
		var handled bool
		state, handled = mem.Write(state, address, (value>>i)&1)
		assert.True(t, handled)
	}
	return state
}

func assertMapping(t *testing.T, mem *Mapper, expected [4]int) {
	t.Helper()
	for i, want := range expected {
		physical, ok := mem.Resolve(uint16(0x8000 + i*0x2000))
		assert.True(t, ok)
		assert.Equal(t, want, physical)
	}
}

func TestLegacyBusConflictCandidates(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 4*0x4000),
	}
	cart.PRG[0] = 1
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, cart)
	assert.NoError(t, err)
	var offsets []int
	for state := range mem.WriteCandidates(mem.Snapshot(), 0x8000, 3) {
		offsets = append(offsets, mem.Mapping(state)[4])
	}
	assert.Equal(t, []int{3 * 0x4000, 0x4000}, offsets)
}

func TestMMC3PartialWrites(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	state, _ := mem.Write(mem.PowerOn(), 0x8000, 6)

	// An unknown swap mode bit keeps the known swap mode.
	state, handled := mem.WritePartial(state, 0x8000, 6, 0x07)
	assert.True(t, handled)
	assert.True(t, state.known(mmc3Swap))
	assert.Equal(t, byte(6), state.registers[mmc3Target])

	state, _ = mem.Write(state, 0x8001, 3)
	assert.Equal(t, byte(3), state.registers[mmc3R6])

	// A data write with an unknown target does not change the PRG banks.
	unknown, _ := mem.WritePartial(state, 0x8000, 0, 0)
	assert.False(t, unknown.known(mmc3Target))
	unknown, _ = mem.Write(unknown, 0x8001, 5)
	assert.Equal(t, mem.Mapping(state), mem.Mapping(unknown))

	// A data write with unknown bank bits makes the target register unknown.
	state, _ = mem.WritePartial(state, 0x8001, 0, 0)
	assert.False(t, state.known(mmc3R6))
}

func TestInheritAndCompose(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	caller := mem.PowerOn()
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 3}, {0x8000, 7}, {0x8001, 4}} {
		caller, _ = mem.Write(caller, write[0], byte(write[1]))
	}

	// The function keeps the swap mode and inherits the bank select target,
	// R6, and R7.
	entry := mem.Inherit(caller, 1<<mmc3Swap)
	assert.Equal(t, uint8(1<<mmc3Target|1<<mmc3R6|1<<mmc3R7), entry.Inherited())
	assert.Equal(t, uint8(1<<mmc3R6), mem.Depends(entry, 0x8000))
	assert.Equal(t, uint8(0), mem.Depends(entry, 0xe000))

	// A data write uses the target of the caller. A bank select write does not.
	assert.Equal(t, uint8(1<<mmc3Target), mem.WriteDepends(entry, 0x8001, 5, 0xff))
	assert.Equal(t, uint8(0), mem.WriteDepends(entry, 0x8000, 7, 0xff))

	// The function selects and writes R7. The return keeps that write and
	// gets R6 from the caller.
	exit, _ := mem.Write(entry, 0x8000, 7)
	exit, _ = mem.Write(exit, 0x8001, 5)
	returned := mem.Compose(caller, exit)
	assert.Equal(t, byte(3), returned.registers[mmc3R6])
	assert.Equal(t, byte(5), returned.registers[mmc3R7])
	assert.Equal(t, uint8(0), returned.Inherited())
}

func TestCommonState(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	first, _ := mem.Write(mem.PowerOn(), 0x8000, 6)
	first, _ = mem.Write(first, 0x8001, 1)
	second, _ := mem.Write(first, 0x8001, 2)
	states := []Snapshot{mem.PowerOn(), first, second}

	// The power-on state has no known value. The swap mode has one value,
	// R6 has two values.
	common := mem.CommonState(slices.Values(states))
	assert.True(t, common.known(mmc3Swap))
	assert.False(t, common.known(mmc3R6))
	assert.False(t, common.known(mmc3Target))
}

func TestWidenKeepsEqualRegisters(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	left := mem.PowerOn()
	right := mem.PowerOn()
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 3}, {0x8000, 7}, {0x8001, 4}} {
		left, _ = mem.Write(left, write[0], byte(write[1]))
	}
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 5}, {0x8000, 7}, {0x8001, 4}} {
		right, _ = mem.Write(right, write[0], byte(write[1]))
	}

	// R6 differs and becomes unknown. R7 and the swap mode keep their values.
	joined := mem.Widen(left, right)
	assert.False(t, joined.known(mmc3R6))
	assert.Equal(t, byte(4), joined.registers[mmc3R7])
	assert.True(t, joined.known(mmc3Swap))
	_, mapped := mem.ReadSnapshot(joined, 0x8000)
	assert.False(t, mapped)
	_, mapped = mem.ReadSnapshot(joined, 0xa000)
	assert.True(t, mapped)
	assert.Equal(t, left, mem.Widen(left, left))
}

func TestViewBuilderHintKeepsMapping(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	explored := mem.PowerOn()
	emulated := mem.PowerOn()
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 3}, {0x8000, 7}, {0x8001, 4}} {
		explored, _ = mem.Write(explored, write[0], byte(write[1]))
	}
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 3}, {0x8000, 7}, {0x8001, 5}} {
		emulated, _ = mem.Write(emulated, write[0], byte(write[1]))
	}

	// The hint is added first. It joins the view of bank 3 without making
	// the different bank at $A000 unmapped, and it creates the view of bank 5.
	builder := mem.NewViewBuilder()
	builder.Add(emulated, 0x8010, HintLocation)
	builder.Add(emulated, 0xa000, HintLocation)
	builder.Add(explored, 0x8000, EntryLocation)

	views := builder.Views()
	assert.Len(t, views, 2)
	assert.Equal(t, 3, views[0].Bank)
	assert.Equal(t, mem.Mapping(explored), views[0].Mapping)
	assert.Equal(t, []uint16{0x8000}, views[0].Entries)
	assert.Equal(t, []uint16{0x8010}, views[0].Hints)
	assert.Equal(t, 5, views[1].Bank)
	assert.Equal(t, []uint16{0xa000}, views[1].Hints)
}

func TestViewBuilderCountsKnownCode(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	known := mem.PowerOn()
	for _, write := range [][2]uint16{{0x8000, 6}, {0x8001, 3}} {
		known, _ = mem.Write(known, write[0], byte(write[1]))
	}
	other, _ := mem.Write(known, 0x8001, 4)

	// The joined state has an unknown bank at $8000. A guess selects bank 3
	// again, but its code is no evidence that the program selects the bank.
	guesses := mem.ResolveGuess(mem.Widen(known, other), 0x8000)
	index := slices.IndexFunc(guesses, func(state Snapshot) bool {
		physical, ok := mem.Mapping(state).Physical(0x8000)
		return ok && physical == 3*0x2000
	})
	assert.True(t, index >= 0)

	builder := mem.NewViewBuilder()
	builder.Add(guesses[index], 0x8000, EntryLocation)
	builder.Add(guesses[index], 0x8002, CodeLocation)
	builder.Add(known, 0x8000, CodeLocation)

	views := builder.Views()
	assert.Len(t, views, 1)
	assert.Equal(t, []uint16{0x8000, 0x8002}, views[0].Code)
	assert.Equal(t, 1, views[0].Known)
}

func TestViewBuilderRecordsWrittenModes(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	// Swap mode 1 maps the second-last bank at $8000.
	written, _ := mem.Write(mem.PowerOn(), 0x8000, 0x46)

	// A guess of swap mode 0 with R6 = 6 maps the same bank at $8000.
	guesses := mem.ResolveGuess(mem.PowerOn(), 0x8000)
	index := slices.IndexFunc(guesses, func(state Snapshot) bool {
		physical, ok := mem.Mapping(state).Physical(0x8000)
		return ok && physical == 6*0x2000 && state.registers[mmc3Swap] == 0
	})
	assert.True(t, index >= 0)

	builder := mem.NewViewBuilder()
	builder.Add(written, 0x8000, EntryLocation)
	builder.Add(guesses[index], 0x8002, EntryLocation)
	builder.Add(mem.PowerOn(), 0xe000, EntryLocation)

	views := builder.Views()
	assert.Len(t, views, 2)
	assert.Equal(t, 6, views[0].Bank)
	assert.Equal(t, []Snapshot{mem.Modes(written)}, views[0].Modes)
	assert.Empty(t, views[1].Modes)
}
