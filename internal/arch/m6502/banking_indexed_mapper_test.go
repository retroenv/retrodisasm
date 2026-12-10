package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestUnknownIndexedMapperWriteChangesBank(t *testing.T) {
	for _, code := range [][]byte{
		{0xae, 0x16, 0x40, 0xa9, 2, 0x9d, 0, 0xa0},
		{0xac, 0x16, 0x40, 0xa9, 2, 0x99, 0, 0xa0},
		{0xa9, 0, 0x85, 0x10, 0xa9, 0xa0, 0x85, 0x11,
			0xac, 0x16, 0x40, 0xa9, 2, 0x91, 0x10},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		entry := []byte{0xa9, 0, 0x8d, 0, 0xa0}
		entry = append(entry, code...)
		entry = append(entry, 0x4c, 0, 0x80)
		copy(cart.PRG[0xe000:], entry)
		cart.PRG[0] = 0x60
		cart.PRG[0x4000] = 0x60
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
		for mark, kind := range ex.marks {
			if mark.pc == 0x8000 && mem.Mapping(mark.state)[4] == 0x4000 {
				assert.True(t, kind == mapper.EntryLocation || kind == mapper.CallLocation)
			}
		}
		for loc, regs := range ex.seen {
			if loc.pc != 0xe000+5+uint16(len(code)) || mem.Mapping(loc.state)[4] != 0x4000 {
				continue
			}
			index := regs.y
			if code[0] == 0xae {
				index = regs.x
			}
			assert.Equal(t, knownByte{}, index)
		}
	}
}

func TestPartialIndexSelectsOnlyMMC3DataRegister(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 0, 0x8d, 1, 0x80,
		0xad, 0x16, 0x40, 0x29, 0xfe, 0xaa,
		0xa9, 2, 0x9d, 1, 0x80, 0x4c, 0, 0xa0,
	})
	cart.PRG[0] = 0x60
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x4000
	}, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0
	}, 0xa000))
}

func TestUnknownIndexedMapperWriteRequestsStoredValue(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x8d, 0, 0xa0, 0xa9, 2, 0x20, 0, 0xe1, 0x4c, 0, 0x80})
	copy(cart.PRG[0xe100:], []byte{0xae, 0x16, 0x40, 0x9d, 0, 0xa0, 0x60})
	cart.PRG[0] = 0x60
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
}

func TestIndexedMapperWriteKeepsWrappedRAMPath(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 66,
		PRG:    make([]byte, 0x10000),
	}
	for i := range cart.PRG {
		cart.PRG[i] = 0xff
	}
	for bank := range 2 {
		base := bank * 0x8000
		copy(cart.PRG[base+0x6000:], []byte{
			0x9d, 0xff, 0xff, 0xa5, 0, 0xc9, 0x10, 0xd0, 3,
			0x4c, 0, 0xb1, 0x4c, 0, 0xb2,
		})
		cart.PRG[base+0x3100] = 0x60
		cart.PRG[base+0x3200] = 0x60
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state, handled := mem.Write(mem.PowerOn(), 0x8000, 0)
	assert.True(t, handled)
	regs := registers{
		a: fullyKnown(0x10),
		x: knownByte{mask: 0xfe},
	}
	regs.ram.write(0, fullyKnown(0x42))
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.enqueue(flowLocation{
		context: rootContext,
		state:   state,
		pc:      0xe000,
	}, regs)
	assert.NoError(t, ex.explore(t.Context()))
	for bank := range 2 {
		matches := lowerBank(bank * 0x8000)
		assert.Equal(t, bank == 0, markedEntry(mem, ex, matches, 0xb100))
		assert.Equal(t, bank == 1, markedEntry(mem, ex, matches, 0xb200))
	}
}

func TestIndexedMapperWriteKeepsTransferredValue(t *testing.T) {
	for _, transfer := range []byte{0xaa, 0xa8} {
		regs := registers{}
		copyRegister := flowInstruction{
			op: cpu6502.Opcodes[transfer],
		}
		regs = copyRegister.apply(nil, mapper.Snapshot{}, regs)
		opcode := byte(0x9d)
		if transfer == 0xa8 {
			opcode = 0x99
		}
		store := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0xff94,
		}
		concrete := store.withWriteIndex(regs, 3)
		assert.Equal(t, fullyKnown(3), concrete.a)
	}
}

func TestIndexedMapperWriteRequestsInheritedLatch(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 0, 0x8d, 1, 0x80,
		0xa9, 2, 0x20, 0, 0xe1, 0x4c, 0, 0xa0,
	})
	copy(cart.PRG[0xe100:], []byte{0x48, 0xad, 0x16, 0x40, 0x29, 0xfe, 0xaa, 0x68, 0x9d, 1, 0x80, 0x60})
	cart.PRG[0] = 0x60
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x4000
	}, 0xa000))
	assert.False(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0
	}, 0xa000))
}

func TestIndexedModifyUpdatesSharedMapperRAM(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 34,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x4000),
	}
	for bank := range 2 {
		base := bank * 0x8000
		copy(cart.PRG[base+0x6000:], []byte{
			0xfe, 0xfc, 0x7f, 0xad, 0xfd, 0x7f, 0xc9, 1, 0xd0, 3,
			0x4c, 0, 0xb1, 0x4c, 0, 0xb2,
		})
		cart.PRG[base+0x3100] = 0x60
		cart.PRG[base+0x3200] = 0x60
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state, handled := mem.Write(mem.PowerOn(), 0x7ffd, 0)
	assert.True(t, handled)
	regs := registers{
		x: knownByte{mask: 0xfe},
	}
	address, access := mem.RAM(state, 0x7ffd)
	assert.Equal(t, mapper.RAMRead|mapper.RAMWrite, access)
	regs.ram.write(address, fullyKnown(0))
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.enqueue(flowLocation{
		context: rootContext,
		state:   state,
		pc:      0xe000,
	}, regs)
	assert.NoError(t, ex.explore(t.Context()))
	for bank := range 2 {
		matches := lowerBank(bank * 0x8000)
		assert.Equal(t, bank == 1, markedEntry(mem, ex, matches, 0xb100))
		assert.Equal(t, bank == 0, markedEntry(mem, ex, matches, 0xb200))
	}
}

func TestNonuniformIndexedMapperWriteKeepsGuessedPaths(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 0, 0x8d, 1, 0x80,
		0xad, 0x16, 0x40, 0x29, 1, 0xaa,
		0xa9, 2, 0x9d, 0, 0x80, 0x4c, 0, 0xa0,
	})
	cart.PRG[0] = 0x60
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	for _, bank := range []int{0, 0x4000} {
		assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
			return key[5] == bank
		}, 0xa000))
	}
	for mark, kind := range ex.marks {
		if mark.pc == 0xa000 {
			assert.True(t, kind == mapper.SpeculativeLocation || kind == mapper.SpeculativeCallLocation)
		}
	}
}
