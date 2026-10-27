package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreROMTableIndexInputs(t *testing.T) {
	for _, test := range []struct {
		name      string
		returned  bool
		registers bool
	}{
		{name: "local jump"},
		{name: "returned registers", returned: true, registers: true},
		{name: "returned RAM", returned: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			reset := []byte{0xa2, 1, 0x20, 0, 0xe1}
			helper := bytes.Repeat([]byte{0xea}, 33)
			// The Y-indexed value is discarded before a pointer uses it.
			helper = append(helper, 0xb9, 0, 0xe3)
			if test.registers {
				helper = append(helper, 0xbd, 0, 0xe3, 0xbc, 2, 0xe3, 0x60)
				reset = append(reset, 0x85, 0x40, 0x84, 0x41, 0x6c, 0x40, 0)
			} else {
				helper = append(helper, 0xbd, 0, 0xe3, 0x85, 0x40, 0xea, 0xbd, 2, 0xe3, 0x85, 0x41)
				if test.returned {
					helper = append(helper, 0xa9, 0, 0x60)
					reset = append(reset, 0x6c, 0x40, 0)
				} else {
					helper = append(helper, 0x6c, 0x40, 0)
					reset = append(reset, 0x4c, 0, 0x80)
				}
			}
			copy(cart.PRG[0xe000:], reset)
			copy(cart.PRG[0xe100:], helper)
			copy(cart.PRG[0xe300:], []byte{0, 0x80, 0, 0xe4})
			copy(cart.PRG[0xe480:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
			cart.PRG[0x4000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			assert.True(t, ex.needs[0xe100]&cpuDependency(entryX) != 0)
			assert.Equal(t, dependency(0), ex.needs[0xe100]&cpuDependency(entryY))
		})
	}
}

func TestExploreROMTableRAMIndex(t *testing.T) {
	for _, test := range []struct {
		name    string
		unknown bool
	}{
		{name: "known input"},
		{name: "supplied unknown input", unknown: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			reset := make([]byte, 0, 12)
			if test.unknown {
				reset = append(reset, 0xad, 0x16, 0x40)
			} else {
				reset = append(reset, 0xa9, 1)
			}
			reset = append(reset, 0x8d, 0x10, 2, 0x20, 0, 0xe1, 0x4c, 0, 0x80)
			copy(cart.PRG[0xe000:], reset)
			copy(cart.PRG[0xe100:], []byte{
				0xae, 0x10, 2, 0xbd, 0, 0xe3, 0x85, 0x40, 0xea,
				0xbd, 2, 0xe3, 0x85, 0x41, 0x6c, 0x40, 0,
			})
			copy(cart.PRG[0xe300:], []byte{0, 0x80, 0, 0xe4})
			copy(cart.PRG[0xe480:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
			cart.PRG[0x4000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.False(t, ex.limited)
			assert.Equal(t, !test.unknown, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			inputs := requestedRAMInputs(ex, 0xe100)
			assert.True(t, inputs.contains(0x210))
		})
	}
}

func TestROMIndexDependenciesDoNotEstablishEquality(t *testing.T) {
	value := knownByte{from: derivedInput | entryX}
	exit := registers{
		a: value,
		y: value,
	}
	caller := registers{x: fullyKnown(1)}
	returned := composeRegisters(caller, exit)
	assert.Equal(t, registerEqualities(0), returned.equal)
	assert.Equal(t, knownByte{}, returned.a)
	inputs := exit.derivedReturnInputs()
	assert.Equal(t, cpuDependency(entryX), inputs.cpu)
	assert.Equal(t, ramInputs{}, inputs.ram)
}
