package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestDeferredRAMCopy(t *testing.T) {
	for _, test := range []struct {
		name         string
		load, store  []byte
		unknownIndex bool
		want         bool
	}{
		{name: "accumulator", load: []byte{0xb1, 0x10}, store: []byte{0x85, 0x20}, want: true},
		{name: "X", load: []byte{0xae, 0, 0x60}, store: []byte{0x8e, 0, 2}, want: true},
		{name: "Y", load: []byte{0xac, 0, 0x60}, store: []byte{0x84, 0x20}, want: true},
		{name: "indexed destination", load: []byte{0xb1, 0x10}, store: []byte{0x9d, 0, 2}, want: true},
		{name: "unknown destination", load: []byte{0xb1, 0x10}, store: []byte{0x9d, 0, 2}, unknownIndex: true},
		{name: "changed destination index", load: []byte{0xbe, 0, 0x60}, store: []byte{0x86, 0x20}, want: true},
		{name: "wrong register", load: []byte{0xb1, 0x10}, store: []byte{0x86, 0x20}},
		{name: "mapper", load: []byte{0xb1, 0x10}, store: []byte{0x8d, 0, 0xa0}},
		{name: "I/O", load: []byte{0xb1, 0x10}, store: []byte{0x8d, 7, 0x20}},
		{name: "branch", load: []byte{0xb1, 0x10}, store: []byte{0xd0, 2}},
		{name: "ROM source", load: []byte{0xad, 0, 0xe2}, store: []byte{0x85, 0x20}},
		{name: "literal source", load: []byte{0xa9, 2}, store: []byte{0x85, 0x20}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], test.load)
			copy(cart.PRG[0xe000+len(test.load):], test.store)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			loc := flowLocation{
				state:   mem.Snapshot(),
				pc:      0xe000,
				context: rootContext,
			}
			regs := registers{
				x: fullyKnown(1),
				y: fullyKnown(0),
			}
			regs.ram.write(0x10, fullyKnown(0))
			regs.ram.write(0x11, fullyKnown(0x60))
			if test.unknownIndex {
				regs.x = knownByte{}
			}
			ins, valid := readFlowInstruction(mem, loc.state, loc.pc)
			assert.True(t, valid)
			assert.Equal(t, test.want, ex.defersCopiedRAMInput(loc, ins, regs))
		})
	}
}
