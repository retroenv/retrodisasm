package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type shiftIndexTest struct {
	name     string
	opcode   byte
	shifts   int
	indexY   bool
	ram      bool
	returned bool
	unknown  bool
}

func TestExploreShiftedROMIndexInput(t *testing.T) {
	for _, test := range []shiftIndexTest{
		{
			name:   "left shift CPU input and X index",
			opcode: 0x0a,
			shifts: 1,
		},
		{
			name:   "left shifts RAM input and Y index",
			opcode: 0x0a,
			shifts: 2,
			ram:    true,
			indexY: true,
		},
		{
			name:     "right shifts RAM input returned pointer",
			opcode:   0x4a,
			shifts:   2,
			ram:      true,
			returned: true,
		},
		{
			name:    "unknown CPU input",
			opcode:  0x4a,
			shifts:  1,
			indexY:  true,
			unknown: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := shiftIndexCartridge(test)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.False(t, ex.limited)
			assert.Equal(t, !test.unknown, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			if test.ram {
				inputs := requestedRAMInputs(ex, 0xe100)
				assert.True(t, inputs.contains(0x210))
			} else {
				assert.True(t, ex.needs[0xe100]&cpuDependency(entryA) != 0)
			}
		})
	}
}

func TestShiftInputOnlyMarksUnknownResults(t *testing.T) {
	for _, opcode := range []byte{0x0a, 0x4a} {
		ins := flowInstruction{
			op: cpu6502.Opcodes[opcode],
		}
		unknown := ins.shiftAccumulator(knownByte{
			from: entryX,
		})
		assert.Equal(t, entryX, unknown.from.inputSource())
		caller := registers{
			x: fullyKnown(3),
		}
		assert.Equal(t, ins.shiftAccumulator(caller.x), caller.resolve(unknown))
		mask := byte(0x7f)
		if opcode == 0x4a {
			mask = 0xfe
		}

		known := ins.shiftAccumulator(knownByte{
			mask: mask,
			from: entryX,
		})
		assert.Equal(t, fullyKnown(0), known)
	}
}

func shiftIndexCartridge(test shiftIndexTest) *cartridge.Cartridge {
	value := byte(1)
	index := value << test.shifts
	if test.opcode == 0x4a {
		value = 16
		index = value >> test.shifts
	}
	reset := []byte{0xa9, value}
	if test.unknown {
		reset = []byte{0xad, 0x16, 0x40}
	}
	helper := bytes.Repeat([]byte{0xea}, 33)
	if test.ram {
		reset = append(reset, 0x8d, 0x10, 2)
		helper = append(helper, 0xad, 0x10, 2)
	}
	reset = append(reset, 0x20, 0, 0xe1, 0x6c, 0x40, 0)
	helper = append(helper, bytes.Repeat([]byte{test.opcode}, test.shifts)...)
	transfer := byte(0xaa)
	load := byte(0xbd)
	if test.indexY {
		transfer = 0xa8
		load = 0xb9
	}
	helper = append(helper, transfer, load, 0, 0xe3, 0x85, 0x40, load, 1, 0xe3, 0x85, 0x41)
	if test.returned {
		helper = append(helper, 0x60)
	} else {
		helper = append(helper, 0x6c, 0x40, 0)
	}

	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[0xe100:], helper)
	copy(cart.PRG[0xe300+int(index):], []byte{0x80, 0xe4})
	copy(cart.PRG[0xe480:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
