package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestSharedFunctionKeepsCallerROMValues(t *testing.T) {
	for _, test := range []struct {
		name   string
		target uint16
	}{
		{name: "direct", target: 0xe100},
		{name: "nested", target: 0xe000},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x60})
			cart.PRG[0] = 0x11
			cart.PRG[0x2000] = 0x22
			copy(cart.PRG[0xe100:], []byte{0xad, 0, 0x80, 0x85, 0x10, 0x60})
			cart.PRG[0xe200] = 0x60
			cart.PRG[0xe300] = 0x60
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			for bank := range byte(2) {
				state, handled := mem.Write(mem.PowerOn(), 0xa000, bank)
				assert.True(t, handled)
				ex.callFrom(test.target, returnSite{
					context: rootContext,
					state:   state,
					pc:      0xe200 + uint16(bank)*0x100,
				})
			}
			assert.NoError(t, ex.explore(t.Context()))
			want := map[uint16]byte{
				0xe200: 0x11,
				0xe300: 0x22,
			}
			seen := make(map[uint16]byte)
			for loc, regs := range ex.seen {
				value, ok := want[loc.pc]
				if loc.context == rootContext && ok {
					assert.Equal(t, fullyKnown(value), regs.a)
					assert.Equal(t, fullyKnown(value), regs.ram.read(0x10))
					seen[loc.pc] = value
				}
			}
			assert.Equal(t, want, seen)
		})
	}
}
