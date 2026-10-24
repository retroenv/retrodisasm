package mapper

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestResolvedUnknownBanksRemainGuesses(t *testing.T) {
	for _, id := range []uint16{1, 2, 4, 7, 9, 10} {
		t.Run(strconv.Itoa(int(id)), func(t *testing.T) {
			mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
				Mapper: id,
				PRG:    make([]byte, 0x20000),
			})
			assert.NoError(t, err)
			state := mem.Snapshot()
			alternatives := mem.ResolveGuess(mem.Inherit(state, 0), 0x8000)
			assert.NotEmpty(t, alternatives)
			for _, candidate := range alternatives {
				_, mapped := mem.ReadSnapshot(candidate, 0x8000)
				assert.True(t, mapped)
				_, mapped = mem.ReadSnapshot(candidate.WithoutGuesses(), 0x8000)
				assert.False(t, mapped)
				assert.Equal(t, mem.Modes(state), mem.Modes(candidate))
				views := mem.NewViewBuilder()
				views.Add(candidate, 0x8000, CodeLocation)
				result := views.Views()
				assert.Len(t, result, 1)
				assert.Equal(t, 0, result[0].Known)
			}
			_, mapped := mem.ReadSnapshot(state.WithoutGuesses(), 0x8000)
			assert.True(t, mapped)
		})
	}
}

func TestCallStateKeepsBankGuesses(t *testing.T) {
	mem := latchMapper(t, 9, 0x20000)
	caller := mem.ResolveGuess(mem.PowerOn(), 0x8000)[2]
	entry := mem.Inherit(caller, 0)
	bound := mem.Bind(entry, caller, entry.Inherited())
	for _, state := range []Snapshot{bound, mem.Compose(caller, entry), mem.Compose(caller, bound)} {
		assert.Equal(t, mem.Mapping(caller), mem.Mapping(state))
		_, mapped := mem.ReadSnapshot(state.WithoutGuesses(), 0x8000)
		assert.False(t, mapped)
	}

	// An explicit bank write replaces the inherited guess.
	written, handled := mem.Write(bound, 0xa000, 3)
	assert.True(t, handled)
	returned := mem.Compose(caller, written)
	assert.Equal(t, 3*0x2000, mem.Mapping(returned.WithoutGuesses())[4])

	// A guessed exit cannot change the confidence of an inherited known bank.
	known, handled := mem.Write(caller, 0xa000, 1)
	assert.True(t, handled)
	returned = mem.Compose(known, bound)
	assert.Equal(t, 0x2000, mem.Mapping(returned.WithoutGuesses())[4])
}

func TestBoundReadRegisters(t *testing.T) {
	mem := latchMapper(t, 9, 0x10000)
	caller, handled := mem.Write(mem.PowerOn(), 0xa000, 1)
	assert.True(t, handled)
	entry := mem.Inherit(caller, 0)
	bound := mem.Bind(entry, caller, entry.Inherited())
	assert.Equal(t, uint8(1), mem.BoundReadRegisters(bound, 0x8000))
	assert.Equal(t, uint8(0), mem.BoundReadRegisters(bound, 0xe000))
	assert.Equal(t, uint8(0), mem.BoundReadRegisters(bound, 0x100))
	assert.Equal(t, uint8(0), mem.BoundReadRegisters(entry, 0x8000))
	assert.Equal(t, uint8(0), mem.BoundReadRegisters(caller, 0x8000))
}

func TestViewHandlersRequireKnownBanks(t *testing.T) {
	mem := latchMapper(t, 9, 0x10000)
	state := mem.ResolveGuess(mem.PowerOn(), 0x8000)[2]
	views := mem.NewViewBuilder()
	views.Add(state, 0x8000, HandlerLocation)
	result := views.Views()
	assert.Len(t, result, 1)
	assert.Empty(t, result[0].Handlers)
	assert.Equal(t, []uint16{0x8000}, result[0].Speculative)
	state, handled := mem.Write(state, 0xa000, 2)
	assert.True(t, handled)
	views.Add(state, 0x8000, HandlerLocation)
	result = views.Views()
	assert.Equal(t, []uint16{0x8000}, result[0].Handlers)
	assert.Equal(t, []uint16{0x8000}, result[0].Entries)
	assert.Empty(t, result[0].Speculative)
}

func TestSpeculativeViewEntriesKeepStrongerEvidence(t *testing.T) {
	mem := latchMapper(t, 9, 0x10000)
	state := mem.Snapshot()
	views := mem.NewViewBuilder()
	views.Add(state, 0xe010, SpeculativeLocation)
	views.Add(state, 0xe020, SpeculativeLocation)
	views.Add(state, 0xe010, EntryLocation)
	result := views.Views()
	assert.Len(t, result, 1)
	assert.Equal(t, []uint16{0xe010}, result[0].Entries)
	assert.Equal(t, []uint16{0xe020}, result[0].Speculative)
	assert.Equal(t, []uint16{0xe010, 0xe020}, result[0].Code)
}

func TestGuessedViewEntriesCanBecomeKnown(t *testing.T) {
	mem := latchMapper(t, 9, 0x10000)
	state := mem.ResolveGuess(mem.PowerOn(), 0x8000)[2]
	views := mem.NewViewBuilder()
	views.Add(state, 0x8000, EntryLocation)
	views.Add(state, 0x8010, CallLocation)
	result := views.Views()
	assert.Len(t, result, 1)
	assert.Empty(t, result[0].Entries)
	assert.Equal(t, []uint16{0x8010}, result[0].Calls)
	assert.Equal(t, []uint16{0x8000, 0x8010}, result[0].Speculative)
	state, _ = mem.Write(state, 0xa000, 2)
	views.Add(state, 0x8000, EntryLocation)
	views.Add(state, 0x8010, CallLocation)
	result = views.Views()
	assert.Len(t, result, 1)
	assert.Equal(t, []uint16{0x8000}, result[0].Entries)
	assert.Equal(t, []uint16{0x8010}, result[0].Calls)
	assert.Empty(t, result[0].Speculative)
}

func TestResolveBoundMarksUnknownCallerBanksAsGuesses(t *testing.T) {
	mem := latchMapper(t, 9, 0x20000)
	caller := mem.PowerOn()
	entry := mem.Bind(mem.Inherit(caller, 0), caller, 1)
	candidates := mem.ResolveBound(entry, 0x8000, 1)
	assert.Len(t, candidates, mem.StateCount())
	for _, candidate := range candidates {
		_, mapped := mem.ReadSnapshot(candidate, 0x8000)
		assert.True(t, mapped)
		_, mapped = mem.ReadSnapshot(candidate.WithoutGuesses(), 0x8000)
		assert.False(t, mapped)
		assert.Equal(t, uint8(1), candidate.bound)
		assert.Equal(t, caller, mem.Compose(caller, candidate))
	}

	assert.Equal(t, []Snapshot{caller}, mem.ResolveBound(caller, 0xe000, 1))
	known, handled := mem.Write(caller, 0xa000, 3)
	assert.True(t, handled)
	assert.Equal(t, []Snapshot{known}, mem.ResolveBound(known, 0x8000, 1))
}

func TestForgetGuessesKeepsCallerRegister(t *testing.T) {
	mem := latchMapper(t, 9, 0x20000)
	caller := mem.ResolveGuess(mem.PowerOn(), 0x8000)[2]
	bound := mem.Bind(mem.Inherit(caller, 0), caller, 1)
	forgotten := mem.ForgetGuesses(bound, 0xe000)
	assert.Equal(t, uint8(1), forgotten.Inherited())
	assert.Equal(t, caller, mem.Compose(caller, forgotten))
	assert.Equal(t, bound, mem.ForgetGuesses(bound, 0x8000))

	// A guess with no caller dependency becomes an unknown value.
	assert.Equal(t, mem.PowerOn(), mem.ForgetGuesses(caller, 0xe000))
	// A write replaces the caller's value and must survive a return.
	written, handled := mem.Write(bound, 0xa000, 3)
	assert.True(t, handled)
	assert.Equal(t, written, mem.ForgetGuesses(written, 0xe000))
	assert.Equal(t, written, mem.Compose(caller, written))
}

func TestWidenKeepsCallerRegister(t *testing.T) {
	mem := latchMapper(t, 9, 0x20000)
	caller, handled := mem.Write(mem.PowerOn(), 0xa000, 2)
	assert.True(t, handled)
	other, handled := mem.Write(caller, 0xa000, 3)
	assert.True(t, handled)
	entry := mem.Inherit(caller, 0)
	left := mem.Bind(entry, caller, 1)
	right := mem.Bind(entry, other, 1)
	for _, pair := range [][2]Snapshot{{left, right}, {left, entry}, {entry, right}} {
		joined := mem.Widen(pair[0], pair[1])
		assert.Equal(t, entry, joined)
		assert.Equal(t, joined, mem.Widen(pair[1], pair[0]))
		assert.Equal(t, caller, mem.Compose(caller, joined))
		assert.Equal(t, other, mem.Compose(other, joined))
	}

	// If one path writes the register, its value is not always inherited.
	assert.Equal(t, mem.PowerOn(), mem.Widen(left, other))
	assert.Equal(t, mem.PowerOn(), mem.Widen(other, left))
}
