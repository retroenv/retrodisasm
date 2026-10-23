package m6502

import (
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreReturnFromGuessedBank(t *testing.T) {
	for _, test := range []struct {
		name    string
		known   bool
		changed bool
		valid   bool
		want    bool
	}{
		{name: "guessed call returns to data", changed: true},
		{name: "guessed call returns to code", changed: true, valid: true, want: true},
		{name: "known call returns to unofficial code", known: true, changed: true, want: true},
		{name: "known call returns to code", known: true, changed: true, valid: true, want: true},
		{name: "guessed call keeps its bank", want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 4,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0x2000:], []byte{0x20, 0, 0xe1, 0x60})
			copy(cart.PRG[0xe100:], []byte{0xa9, 0x46, 0x8d, 0, 0x80, 0x60})
			if !test.changed {
				cart.PRG[0xe101] = 6
			}
			cart.PRG[0xc003] = 0x02
			if test.valid {
				copy(cart.PRG[0xc003:], []byte{0xa9, 0x42, 0x60})
			}
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			state := returnCallerState(mem, test.known)
			assert.Equal(t, 0x2000, mem.Mapping(state)[4])
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			ex.enqueue(flowLocation{
				context: rootContext,
				state:   state,
				pc:      0x8000,
			}, registers{})
			assert.NoError(t, ex.explore(t.Context()))
			bank := 0x2000
			if test.changed {
				bank = 0xc000
			}
			assert.Equal(t, test.want, markedEntry(mem, ex, func(key mapper.Mapping) bool {
				return key[4] == bank
			}, 0x8003))
			for loc := range ex.seen {
				if loc.pc == 0x8003 && mem.Mapping(loc.state)[4] == bank {
					assert.True(t, test.want)
				}
			}
			assert.Equal(t, test.changed, slices.Contains(ex.results().Stops, mapper.Stop{
				Physical: 0x2000,
				Address:  0x8000,
				Windows:  0x10,
			}))
		})
	}
}

func returnCallerState(mem *mapper.Mapper, known bool) mapper.Snapshot {
	state, _ := mem.Write(mem.PowerOn(), 0x8000, 6)
	if known {
		state, _ = mem.Write(state, 0x8001, 1)
		return state
	}
	for _, candidate := range mem.ResolveGuess(state, 0x8000) {
		if mem.Mapping(candidate)[4] == 0x2000 {
			return candidate
		}
	}
	return state
}

func TestInlineReturnUsesCallBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 6, 0x8d, 0, 0x80, 0xa9, 0, 0x8d, 1, 0x80, 0x4c, 0xfd, 0x9f,
	})
	copy(cart.PRG[0x1ffd:], []byte{0x20, 0, 0xe1})
	copy(cart.PRG[0xe100:], []byte{
		0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
		0xa5, 0x16, 0x18, 0x69, 3, 0xa8,
		0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x60,
	})
	cart.PRG[0x6003] = 0x02
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool { return key[5] == 0x6000 }, 0xa003))
}
