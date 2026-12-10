package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMValueSourceBounds(t *testing.T) {
	for _, address := range []uint16{0, 0xff, 0x100, 0x7ff, 0x800, ramAddressCount - 1} {
		source := entryRAM + valueSource(address)
		offset, valid := source.ramAddress()
		assert.True(t, valid)
		assert.Equal(t, address, offset)
		assert.Equal(t, dependency(0), cpuDependency(source))
		var inputs valueInputs
		inputs.add(source)
		assert.True(t, inputs.ram.contains(address))
		assert.Equal(t, dependency(0), inputs.cpu)
	}
	for _, source := range []valueSource{noEntry, entryA, entryX, entryY, entryRAM + ramAddressCount} {
		_, valid := source.ramAddress()
		assert.False(t, valid)
	}
	assert.Equal(t, dependency(0), cpuDependency(noEntry))
	assert.Equal(t, dependency(1<<10), cpuDependency(entryY))
}

func TestRAMValueSourceCopiesAndWrites(t *testing.T) {
	regs := registers{
		ram: ramConstants{
			sources: true,
		},
	}
	load := flowInstruction{
		op:      cpu6502.Opcodes[0xad],
		operand: 0x1810,
	}
	regs = load.apply(nil, mapper.Snapshot{}, regs)
	want := knownByte{
		from: entryRAM + 0x10,
	}
	assert.Equal(t, want, regs.a)
	transfer := flowInstruction{
		op: cpu6502.Opcodes[0xa8],
	}
	regs = transfer.apply(nil, mapper.Snapshot{}, regs)
	assert.Equal(t, want, regs.y)
	regs.ram.write(0x10, knownByte{})
	assert.Equal(t, knownByte{}, regs.ram.readInput(0x10))
	assert.Equal(t, want, regs.y)
	regs.ram.supplied.add(0x11)
	assert.Equal(t, knownByte{}, regs.ram.readInput(0x11))
	assert.Equal(t, want, joinKnown(want, want))
	assert.Equal(t, knownByte{}, joinKnown(want, knownByte{
		from: entryRAM + 0x11,
	}))
	computed := want.add(1)
	assert.Equal(t, want.from, computed.from.inputSource())
	caller := registers{}
	caller.ram.write(0x10, fullyKnown(5))
	assert.Equal(t, fullyKnown(6), caller.resolve(computed))
	assert.False(t, registerEqualities(0).sameEntry(computed.from, want.from))
	assert.False(t, registerEqualities(0).sameEntry(entryRAM, entryX))
	assert.True(t, registerEqualities(0).sameEntry(entryRAM, entryRAM))
}

func TestReturnedRAMValueSources(t *testing.T) {
	caller := registers{}
	caller.ram.write(0x10, fullyKnown(0x42))
	exit := registers{
		ram: ramConstants{
			sources: true,
		},
	}
	exit.a = exit.ram.readInput(0x10)
	exit.ram.write(0x10, knownByte{})
	exit.ram.write(0x20, exit.a)
	returned := composeRegisters(caller, exit)
	assert.Equal(t, fullyKnown(0x42), returned.a)
	assert.Equal(t, fullyKnown(0x42), returned.ram.read(0x20))
	assert.Equal(t, knownByte{}, returned.ram.readInput(0x10))
	assert.False(t, returned.ram.sources)
	outer := registers{
		ram: ramConstants{
			sources: true,
		},
	}
	nested := composeRegisters(outer, exit)
	assert.Equal(t, exit.a, nested.a)
	assert.Equal(t, exit.a, nested.ram.read(0x20))
	assert.Equal(t, returned, composeRegisters(caller, nested))
}

func TestIndirectAddressesRequestCopiedRAMSources(t *testing.T) {
	for _, opcode := range []byte{0x6c, 0xb1, 0xa1} {
		regs := registers{
			x: fullyKnown(0),
			y: fullyKnown(0),
			ram: ramConstants{
				sources: true,
			},
		}
		regs.ram.write(0x40, regs.ram.readInput(0x10))
		regs.ram.write(0x41, regs.ram.readInput(0x11))
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0x40,
		}
		inputs := ins.indirectInputs(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, dependency(0), inputs.cpu)
		assert.Equal(t, ramInputs{
			zero: [4]uint64{3 << 0x10},
		}, inputs.ram)
		assert.Equal(t, ramInputs{}, ins.ramInputs(nil, mapper.Snapshot{}, regs))
	}
}

func TestExploreRAMCallbackSources(t *testing.T) {
	for _, test := range []struct {
		name      string
		base      uint16
		overwrite bool
		returned  bool
	}{
		{name: "zero page", base: 0x10},
		{name: "CPU RAM", base: 0x210},
		{name: "cartridge RAM", base: 0x6032},
		{name: "saved index before write", base: 0x210, overwrite: true},
		{name: "returned pointer", base: 0x210, returned: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := ramCallbackCartridge(test.base, test.overwrite, test.returned)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			inputs := requestedRAMInputs(ex, 0xe100)
			for _, address := range []uint16{test.base, test.base + 0x11, test.base + 0x21} {
				offset, valid := ramAddress(address)
				assert.True(t, valid)
				assert.True(t, inputs.contains(offset))
			}
			offset, _ := ramAddress(test.base + 0x40)
			assert.False(t, inputs.contains(offset))
		})
	}
}

func TestExploreRAMSourcesForLocalRTSTarget(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0xe2, 0x8d, 0x11, 2, 0xa9, 0x7f, 0x8d, 0x10, 2,
		0x20, 0, 0xe1, 0x60,
	})
	helper := bytes.Repeat([]byte{0xea}, 33)
	helper = append(helper, 0xad, 0x11, 2, 0x48, 0xad, 0x10, 2, 0x48, 0x60)
	copy(cart.PRG[0xe100:], helper)
	cart.PRG[0xe280] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
		return true
	}, 0xe280))
	inputs := requestedRAMInputs(ex, 0xe100)
	assert.True(t, inputs.contains(0x210))
	assert.True(t, inputs.contains(0x211))
}

func ramCallbackCartridge(base uint16, overwrite, returned bool) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		RAM:    1,
		PRG:    make([]byte, 0x10000),
	}
	reset := make([]byte, 0, 21)
	for _, value := range []struct {
		address uint16
		value   byte
	}{
		{address: base, value: 1},
		{address: base + 0x11, value: 0x80},
		{address: base + 0x21, value: 0xe2},
	} {
		reset = append(reset, 0xa9, value.value, 0x8d, byte(value.address), byte(value.address>>8))
	}
	reset = append(reset, 0x20, 0, 0xe1, 0x4c, 0, 0x80)
	copy(cart.PRG[0xe000:], reset)
	outer := bytes.Repeat([]byte{0xea}, 33)
	outer = append(outer, 0xae, byte(base+0x40), byte((base+0x40)>>8),
		0xbd, byte(base+0x50), byte((base+0x50)>>8))
	loads := []byte{0xae, byte(base), byte(base >> 8)}
	if overwrite {
		loads = append(loads, 0xa9, 0, 0x8d, byte(base), byte(base>>8))
	}
	loads = append(loads, 0xbd, byte(base+0x10), byte((base+0x10)>>8),
		0xbc, byte(base+0x20), byte((base+0x20)>>8))
	if returned {
		copy(cart.PRG[0xe180:], append(loads, 0x60))
		outer = append(outer, 0x20, 0x80, 0xe1)
	} else {
		outer = append(outer, loads...)
	}
	copy(cart.PRG[0xe100:], append(outer, 0x20, 0, 0xe2, 0x60))
	copy(cart.PRG[0xe200:], []byte{0x85, 0x40, 0x84, 0x41, 0x6c, 0x40, 0})
	copy(cart.PRG[0xe280:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x60})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart
}
