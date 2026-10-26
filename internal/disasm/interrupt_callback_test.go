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
				RAMInterrupts: []mapper.RAMInterruptProgram{{Entry: entry}},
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
	assert.Equal(t, []mapper.RAMInterruptOrigin{{Vector: cpu6502.NMIAddress}, {Vector: cpu6502.IrqAddress}}, destinations[0].origins)
	index := newExplorationIndex(mapper.Exploration{})
	index.knownCode.Add(codeKey(0xe100, 0xe100))
	seeded := set.New[explorationKey]()
	entries := index.newEntries(dis.mapper, view, destinations, seeded)
	assert.Len(t, entries, 2)
	for i, entry := range entries {
		assert.Equal(t, destinations[0].origins[i].Vector, entry.Vector)
		assert.Equal(t, uint16(0xe100), entry.Address)
		assert.True(t, entry.Speculative)
	}

	assert.Empty(t, index.newEntries(dis.mapper, view, destinations, seeded))
}

func TestViewDiscoveryTracksRAMInterruptEvidence(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{RAMInterrupts: []mapper.RAMInterruptProgram{{Entry: 0x300}}}}
	assert.True(t, previous.matches(mapper.View{RAMInterrupts: []mapper.RAMInterruptProgram{{Entry: 0x300}}}, nil))
	assert.False(t, previous.matches(mapper.View{}, nil))
	retained := previous.retainEntries(mapper.View{RAMInterrupts: []mapper.RAMInterruptProgram{{Entry: 0x400}, {Entry: 0x300}}})
	assert.Equal(t, []mapper.RAMInterruptProgram{{Entry: 0x300}, {Entry: 0x400}}, retained.RAMInterrupts)
}

func TestRAMInterruptPrefixUsesFinalJumpOperands(t *testing.T) {
	prefix := "\x48\xa9\x00\x8d\x00\xe0"
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa0, 0, 0xa2, 0xe1, 0x8c, 7, 3, 0x8e, 8, 3, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 2, 0x60})
	copy(cart.PRG[0xfffa:], []byte{0, 3, 0, 0xe0, 0, 0xb})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	view := mapper.View{
		Bank:    7,
		Origin:  0xe000,
		State:   dis.mapper.PowerOn(),
		Mapping: dis.mapper.Mapping(dis.mapper.PowerOn()),
		Entries: []uint16{0xe000},
		RAMInterrupts: []mapper.RAMInterruptProgram{{
			Entry:  0x300,
			Prefix: prefix,
		}},
	}
	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	_, err = next.analyze(t.Context())
	assert.NoError(t, err)
	destinations := next.unexploredEntries()
	assert.Len(t, destinations, 1)
	assert.Equal(t, []mapper.RAMInterruptOrigin{
		{Vector: cpu6502.NMIAddress, Prefix: prefix},
		{Vector: cpu6502.IrqAddress, Prefix: prefix},
	}, destinations[0].origins)
	entries := newExplorationIndex(mapper.Exploration{}).newEntries(dis.mapper, view, destinations, set.New[explorationKey]())
	assert.Len(t, entries, 2)
	for _, entry := range entries {
		assert.Equal(t, prefix, entry.InterruptPrefix)
		assert.True(t, entry.Vector != 0)
	}
}

func TestParallelRAMInterruptAssignments(t *testing.T) {
	for _, first := range [][2]byte{{0xa9, 0x85}, {0xa2, 0x86}, {0xa0, 0x84}} {
		for _, second := range [][2]byte{{0xa9, 0x85}, {0xa2, 0x86}, {0xa0, 0x84}} {
			for _, reverse := range []bool{false, true} {
				stores := []byte{first[1], 0x2a, second[1], 0x2b}
				if reverse {
					stores = []byte{second[1], 0x2b, first[1], 0x2a}
				}
				code := append([]byte{first[0], 0, second[0], 0xe1}, stores...)
				code = append(code, 0x60)
				cart := &cartridge.Cartridge{
					Mapper: 9,
					PRG:    make([]byte, 0x10000),
				}
				copy(cart.PRG[0xe000:], code)
				cart.PRG[0xe100] = 0x40
				copy(cart.PRG[0xfffa:], []byte{0x29, 0, 0, 0xe0, 0x29, 0})
				dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
				view := mapper.View{
					State:         dis.mapper.PowerOn(),
					Mapping:       dis.mapper.Mapping(dis.mapper.PowerOn()),
					Entries:       []uint16{0xe000},
					RAMInterrupts: []mapper.RAMInterruptProgram{{Entry: 0x29}},
				}
				next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
				assert.NoError(t, err)
				app, err := next.analyze(t.Context())
				assert.NoError(t, err)
				assert.Equal(t, first[0] != second[0], app.PRG[7].Offsets[0x100].Code != "")
			}
		}
	}
}
