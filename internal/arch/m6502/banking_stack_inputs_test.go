package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreComputedRTSRequestsRegisterInputs(t *testing.T) {
	for _, test := range []struct {
		name  string
		reset []byte
		known bool
	}{
		{name: "known", reset: []byte{0xa2, 0x7f, 0xa0, 0xe2}, known: true},
		{name: "unknown", reset: []byte{0xae, 0x16, 0x40, 0xac, 0x16, 0x40}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			reset := test.reset
			reset = append(reset, 0x20, 0, 0xe1, 0x60)
			copy(cart.PRG[0xe000:], reset)
			helper := bytes.Repeat([]byte{0xea}, 33)
			helper = append(helper, 0x98, 0x48, 0x8a, 0x48, 0x60)
			copy(cart.PRG[0xe100:], helper)
			cart.PRG[0xe280] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			found := markedEntry(mem, ex, func(mapper.Mapping) bool {
				return true
			}, 0xe280)
			assert.Equal(t, test.known, found)
			inputs := cpuDependency(entryX) | cpuDependency(entryY)
			assert.Equal(t, inputs, ex.needs[0xe100]&inputs)
		})
	}
}
