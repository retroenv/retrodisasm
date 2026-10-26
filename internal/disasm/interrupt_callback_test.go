package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestConfirmedRAMInterruptUsesParsedAssignment(t *testing.T) {
	for _, entry := range []uint16{0, 0x300, 0xb00, 0x400} {
		t.Run(fmt.Sprintf("%04X", entry), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x8d, 1, 3, 0xa9, 0xe1, 0x8d, 2, 3, 0x60})
			copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			copy(cart.PRG[0xfffa:], []byte{0, 3})
			copy(cart.PRG[0xfffe:], []byte{0, 0xb})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			view := mapper.View{
				Bank:          7,
				Origin:        0xe000,
				State:         dis.mapper.PowerOn(),
				Mapping:       dis.mapper.Mapping(dis.mapper.PowerOn()),
				Entries:       []uint16{0xe000},
				RAMInterrupts: []uint16{entry},
			}
			next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
			assert.NoError(t, err)
			app, err := next.analyze(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, entry == 0x300 || entry == 0xb00, app.PRG[7].Offsets[0x100].Code != "")
			if entry == 0x300 || entry == 0xb00 {
				checkInterruptOrigins(t, next, view)
			}
		})
	}
}

func checkInterruptOrigins(t *testing.T, dis *Disasm, view mapper.View) {
	t.Helper()
	destinations := dis.unexploredEntries()
	assert.Len(t, destinations, 1)
	assert.Equal(t, []uint16{cpu6502.NMIAddress, cpu6502.IrqAddress}, destinations[0].vectors)
	index := newExplorationIndex(mapper.Exploration{})
	index.knownCode.Add(codeKey(0xe100, 0xe100))
	seeded := set.New[explorationKey]()
	entries := index.newEntries(dis.mapper, view, destinations, seeded)
	assert.Len(t, entries, 2)
	for i, entry := range entries {
		assert.Equal(t, destinations[0].vectors[i], entry.Vector)
		assert.Equal(t, uint16(0xe100), entry.Address)
		assert.True(t, entry.Speculative)
	}

	assert.Empty(t, index.newEntries(dis.mapper, view, destinations, seeded))
}

func TestViewDiscoveryTracksRAMInterruptEvidence(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{RAMInterrupts: []uint16{0x300}}}
	assert.True(t, previous.matches(mapper.View{RAMInterrupts: []uint16{0x300}}, nil))
	assert.False(t, previous.matches(mapper.View{}, nil))
	retained := previous.retainEntries(mapper.View{RAMInterrupts: []uint16{0x400, 0x300}})
	assert.Equal(t, []uint16{0x300, 0x400}, retained.RAMInterrupts)
}
