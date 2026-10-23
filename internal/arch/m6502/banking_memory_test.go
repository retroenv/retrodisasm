package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreRAMPointerOutsideZeroPage(t *testing.T) {
	for _, pointer := range []uint16{0x0200, 0x07fe, 0x0a00, 0x1ffe, 0x6038} {
		t.Run(fmt.Sprintf("%04x", pointer), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				RAM:    1,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{
				0xa9, 0x80, 0x8d, byte(pointer), byte(pointer >> 8),
				0xa9, 0xe1, 0x8d, byte(pointer + 1), byte((pointer + 1) >> 8),
				0x6c, byte(pointer), byte(pointer >> 8),
			})
			copy(cart.PRG[0xe180:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
			cart.PRG[0x4000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		})
	}
}

func TestRAMStorageCoversAllRegions(t *testing.T) {
	var first, second ramConstants
	for address := range uint16(ramAddressCount) {
		first.write(address, fullyKnown(byte(address)))
		last := uint16(ramAddressCount-1) - address
		second.write(last, fullyKnown(byte(last)))
	}
	assert.Equal(t, first, second)
	assert.Equal(t, allRAMInputs, first.written)
	for address := range uint16(ramAddressCount) {
		assert.Equal(t, fullyKnown(byte(address)), first.read(address))
	}
	second.write(0x27ff, knownByte{})
	assert.Equal(t, fullyKnown(0xff), first.read(0x27ff))
	joined := first.join(second)
	assert.Equal(t, knownByte{}, joined.read(0x27ff))
	var inputs ramInputs
	inputs.addRange(0x7f0, 0x810)
	selected := first.values.selectInputs(inputs)
	assert.Equal(t, knownByte{}, selected.read(0x7ef))
	assert.Equal(t, fullyKnown(0xff), selected.read(0x7ff))
	assert.Equal(t, fullyKnown(0), selected.read(0x800))
	assert.Equal(t, knownByte{}, selected.read(0x810))
	assert.Equal(t, inputs, inputs.intersect(first.written))
	var exit ramConstants
	exit.write(0x7ff, knownByte{})
	exit.write(0x800, fullyKnown(3))
	returned := first.afterCall(exit)
	assert.Equal(t, knownByte{}, returned.read(0x7ff))
	assert.Equal(t, fullyKnown(3), returned.read(0x800))
	assert.Equal(t, fullyKnown(0xff), returned.read(0x27ff))
}

func TestExploreRAMPointerAcrossCalls(t *testing.T) {
	for _, pointer := range []uint16{0x0200, 0x6038} {
		for _, returned := range []bool{false, true} {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				RAM:    1,
				PRG:    make([]byte, 0x10000),
			}
			stores := []byte{0xa9, 0x80, 0x8d, byte(pointer), byte(pointer >> 8),
				0xa9, 0xe1, 0x8d, byte(pointer + 1), byte((pointer + 1) >> 8)}
			jump := []byte{0x6c, byte(pointer), byte(pointer >> 8)}
			if returned {
				copy(cart.PRG[0xe000:], append([]byte{0x20, 0, 0xe1}, jump...))
				copy(cart.PRG[0xe100:], append(stores, 0x60))
			} else {
				copy(cart.PRG[0xe000:], append(stores, 0x20, 0, 0xe1, 0x4c, 0, 0x80))
				copy(cart.PRG[0xe100:], jump)
			}
			copy(cart.PRG[0xe180:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x60})
			if returned {
				copy(cart.PRG[0xe185:], []byte{0x4c, 0, 0x80})
			}
			cart.PRG[0x4000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		}
	}
}

func TestStackWritesClearOnlyStackRAM(t *testing.T) {
	for _, opcode := range []byte{0x48, 0x08, 0x20} {
		var regs registers
		regs.ram.write(0x10, fullyKnown(1))
		regs.ram.write(0x100, fullyKnown(2))
		regs.ram.write(0x1ff, fullyKnown(3))
		regs.ram.write(0x200, fullyKnown(4))
		ins := flowInstruction{op: cpu6502.Opcodes[opcode]}
		result := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, fullyKnown(1), result.ram.read(0x10))
		assert.Equal(t, knownByte{}, result.ram.read(0x100))
		assert.Equal(t, knownByte{}, result.ram.read(0x1ff))
		assert.Equal(t, fullyKnown(4), result.ram.read(0x200))
		assert.True(t, result.ram.written.contains(0x180))
	}
}

func TestProtectedCartridgeRAMKeepsStoredValue(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		RAM:    1,
		PRG:    make([]byte, 0x8000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	var regs registers
	regs.ram.write(0x838, fullyKnown(5))
	regs.a = fullyKnown(7)
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x8d],
		operand: 0x6038,
	}
	for _, control := range []byte{0, 0x40, 0x80, 0xc0} {
		state, handled := mem.Write(mem.PowerOn(), 0xa001, control)
		assert.True(t, handled)
		result := ins.apply(mem, state, regs)
		stored := fullyKnown(5)
		if control == 0x80 {
			stored = fullyKnown(7)
		}
		assert.Equal(t, stored, result.ram.read(0x838))
		read := stored
		if control&0x80 == 0 {
			read = knownByte{}
		}
		assert.Equal(t, read, result.readMemory(mem, state, 0x6038))
	}
	result := ins.apply(mem, mem.PowerOn(), regs)
	assert.Equal(t, knownByte{}, result.ram.read(0x838))
}

func TestUnknownStoreClearsCartridgeRAMMirrors(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x8000),
		NES2: &cartridge.NES2Metadata{
			RAMSizes: cartridge.RAMSizes{PRGVolatile: 0x800},
		},
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	for _, current := range []*mapper.Mapper{mem, mem.NewTrace(mem.PowerOn())} {
		var regs registers
		regs.ram.write(0x838, fullyKnown(5))
		regs.ram.write(0x938, fullyKnown(6))
		ins := flowInstruction{
			op:      cpu6502.Opcodes[0x9d],
			operand: 0x7800,
		}
		result := ins.apply(current, current.PowerOn(), regs)
		assert.Equal(t, knownByte{}, result.readMemory(current, current.PowerOn(), 0x6038))
		assert.Equal(t, fullyKnown(6), result.readMemory(current, current.PowerOn(), 0x6138))
		assert.True(t, result.ram.written.contains(0x838))
	}
}

func TestCartridgePointerKeepsEntryRegisterInputs(t *testing.T) {
	for _, pointer := range []uint16{0x6038, 0x7838} {
		t.Run(fmt.Sprintf("%04x", pointer), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
				NES2: &cartridge.NES2Metadata{
					RAMSizes: cartridge.RAMSizes{PRGVolatile: 0x800},
				},
			}
			copy(cart.PRG[0xe000:], []byte{0xa9, 0x80, 0xa0, 0xe1, 0x20, 0, 0xe1, 0x4c, 0, 0x80})
			copy(cart.PRG[0xe100:], []byte{
				0x8d, 0x38, 0x60, 0x8c, 0x39, 0x60, 0x6c, byte(pointer), byte(pointer >> 8),
			})
			copy(cart.PRG[0xe180:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x60})
			cart.PRG[0x4000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		})
	}
}
