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
