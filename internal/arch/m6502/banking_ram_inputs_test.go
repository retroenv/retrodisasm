package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreCallerRAMBankInputs(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 66,
		PRG:    make([]byte, 0x20000),
	}
	for bank := range 4 {
		base := bank * 0x8000
		// The caller sets the pointer and bank number. The helper selects
		// the bank with a ROM table that prevents bus conflicts.
		copy(cart.PRG[base+0x7000:], []byte{
			0xa9, 8, 0x85, 0x17, 0xa9, 0x80, 0x85, 0x18,
			0xa9, 0, 0x85, 0xf9, 0xa9, 8, 0x85, 0xf2,
			0x20, 0, 0xf1, 0x6c, 0x17, 0,
		})
		copy(cart.PRG[base+0x7100:], []byte{
			0xa5, 0xf2, 0x0a, 0x0a, 0x05, 0xf9, 0xa8,
			0xb9, 0, 0xf2, 0x99, 0, 0xf2, 0x60,
		})
		cart.PRG[base+0x7220] = 0x20
		cart.PRG[base+8] = 0x60
		copy(cart.PRG[base+0x7ffc:], []byte{0, 0xf0})
	}
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x10000), 0x8008))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x18000), 0x8008))
}

func TestExploreNestedRAMInputs(t *testing.T) {
	for _, test := range []struct {
		name    string
		outer   []byte
		inner   []byte
		clobber bool
	}{
		{
			name:  "direct input",
			outer: []byte{0x20, 0, 0xe2, 0x60},
			inner: []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60},
		},
		{
			name:  "caller register reference",
			outer: []byte{0x85, 0x10, 0xa9, 3, 0x20, 0, 0xe2, 0x60},
			inner: []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60},
		},
		{
			name:  "indirect input",
			outer: []byte{0x20, 0, 0xe2, 0x60},
			inner: []byte{0xa0, 0, 0xb1, 0x11, 0x8d, 0, 0xa0, 0x60},
		},
		{
			name:    "unknown write",
			outer:   []byte{0xad, 0x16, 0x40, 0x85, 0x10, 0x20, 0, 0xe2, 0x60},
			inner:   []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60},
			clobber: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{
				0xa9, 0, 0x85, 0x11, 0xa9, 0xe3, 0x85, 0x12,
				0xa9, 2, 0x85, 0x10, 0x20, 0, 0xe1, 0x4c, 0, 0x80,
			})
			copy(cart.PRG[0xe100:], test.outer)
			copy(cart.PRG[0xe200:], test.inner)
			cart.PRG[0xe300] = 2
			cart.PRG[0x4000] = 0x60
			cart.PRG[0x6000] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			assert.Equal(t, test.clobber, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
		})
	}
}

func TestRAMInputReads(t *testing.T) {
	for _, test := range []struct {
		name      string
		opcode    byte
		operand   uint16
		addresses []uint16
	}{
		{name: "direct", opcode: 0xa5, operand: 0x10, addresses: []uint16{0x10}},
		{name: "mirror", opcode: 0xad, operand: 0x1810, addresses: []uint16{0x10}},
		{name: "indexed wrap", opcode: 0xb5, operand: 0xff, addresses: []uint16{0}},
		{name: "indirect store", opcode: 0x91, operand: 0xff, addresses: []uint16{0, 0xff}},
		{name: "indirect indexed", opcode: 0xa1, operand: 0xff, addresses: []uint16{0, 1}},
		{name: "indirect jump", opcode: 0x6c, operand: 0x8ff, addresses: []uint16{0, 0xff}},
		{name: "stack page", opcode: 0xad, operand: 0x110, addresses: []uint16{0x110}},
		{name: "immediate", opcode: 0xa9, operand: 0x10},
		{name: "store", opcode: 0x85, operand: 0x10},
		{name: "absolute jump", opcode: 0x4c, operand: 0x10},
	} {
		t.Run(test.name, func(t *testing.T) {
			regs := registers{
				x: fullyKnown(1),
			}
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: test.operand,
			}
			var want ramInputs
			for _, address := range test.addresses {
				want.add(address)
			}
			assert.Equal(t, want, ins.ramInputs(nil, mapper.Snapshot{}, regs))
			regs.ram.supplied = want
			assert.Equal(t, ramInputs{}, ins.ramInputs(nil, mapper.Snapshot{}, regs))
			regs.ram = ramConstants{}
			for _, address := range test.addresses {
				regs.ram.write(address, knownByte{})
			}
			assert.Equal(t, ramInputs{}, ins.ramInputs(nil, mapper.Snapshot{}, regs))
		})
	}
}

func TestRAMInputCallEffects(t *testing.T) {
	caller := registers{}
	caller.ram.write(0x10, fullyKnown(2))
	caller.ram.supplied.zero[1] = 1
	inputs := ramInputs{
		zero: [4]uint64{1 << 0x10},
	}
	function := mapper.InstructionLocation{
		ROMOffset: -1,
		Address:   0xe100,
	}
	ex := &mappingExplorer{
		ramNeeds: map[mapper.InstructionLocation]ramInputs{function: inputs},
	}
	callee, ready := ex.callRegisters(callEntry{
		pc: 0xe100,
	}, returnSite{
		context:   rootContext,
		registers: caller,
	})
	assert.True(t, ready)
	assert.Equal(t, fullyKnown(2), callee.ram.read(0x10))
	assert.Equal(t, ramInputs{}, callee.ram.written)
	assert.Equal(t, inputs, callee.ram.supplied)
	returned := composeRegisters(caller, callee)
	assert.Equal(t, caller.ram, returned.ram)
	joined := callee.ram.join(ramConstants{})
	assert.True(t, joined.missing(0x10))
	joined = callee.ram.join(callee.ram)
	assert.False(t, joined.missing(0x10))
}

func TestRAMInputVariants(t *testing.T) {
	cart := ramInterruptTestCart(0, []byte{0x60})
	cart.PRG[0xe100] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	keys := make([]callKey, 0, 5)
	for value := range byte(5) {
		key := callKey{
			entry: callEntry{
				state: mem.PowerOn(),
				pc:    0xe100,
			},
		}
		key.registers.ram.write(0x10, fullyKnown(value))
		key.registers.ram.written = ramInputs{}
		key.registers.ram.supplied.zero[0] = 1 << 0x10
		result := ex.widenRAMInputs(key)
		ex.contexts[result] = len(ex.contexts)
		assert.Equal(t, value < widenLimit, result.registers.ram.read(0x10).known())
		assert.False(t, result.registers.ram.missing(0x10))
		keys = append(keys, result)
	}
	assert.Equal(t, keys[0], ex.widenRAMInputs(keys[0]))
	assert.Equal(t, keys[1], ex.widenRAMInputs(keys[1]))
	assert.Equal(t, keys[2], keys[3])
	assert.Equal(t, knownByte{
		mask: 0xfc,
	}, keys[2].registers.ram.read(0x10))
	assert.Equal(t, knownByte{
		mask: 0xf8,
	}, keys[4].registers.ram.read(0x10))
}

func TestRAMInputsKeepFullZeroPage(t *testing.T) {
	ex := &mappingExplorer{
		ramNeeds:  make(map[mapper.InstructionLocation]ramInputs),
		summaries: []*callSummary{{entry: 0xe100}},
	}
	caller := registers{}
	var inputs ramInputs
	for address := range 256 {
		var input ramInputs
		input.zero[address/64] = uint64(1) << (address % 64)
		ex.dependRAM(0, input)
		inputs.zero[address/64] |= input.zero[address/64]
		caller.ram.write(uint16(address), fullyKnown(byte(address)))
	}
	assert.Equal(t, inputs, requestedRAMInputs(ex, 0xe100))
	callee, ready := ex.callRegisters(callEntry{
		pc: 0xe100,
	}, returnSite{
		context:   rootContext,
		registers: caller,
	})
	assert.True(t, ready)
	assert.Equal(t, caller.ram.values, callee.ram.values)
	assert.Equal(t, ramInputs{}, callee.ram.written)
	assert.Equal(t, inputs, callee.ram.supplied)
	assert.Equal(t, caller.ram, composeRegisters(caller, callee).ram)
}

func TestRAMInputsKeepCallerBanks(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 2, 0x85, 0x10, 0x20, 0, 0xe1, 0x20, 0, 0x80,
		0xa9, 3, 0x85, 0x10, 0x20, 0, 0xe1, 0x4c, 0, 0x80,
	})
	copy(cart.PRG[0xe100:], []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60})
	cart.PRG[0x2000] = 0x60
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x2000), 0x8000))
}

func TestRAMInputsForIndirectJump(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0xff, 0xa9, 0xe2, 0x85, 0,
		0x20, 0, 0xe1, 0x4c, 0, 0x80,
	})
	copy(cart.PRG[0xe100:], []byte{0x6c, 0xff, 8})
	copy(cart.PRG[0xe200:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x60})
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestRAMBankHelperBounds(t *testing.T) {
	for _, test := range []struct {
		name   string
		prefix []byte
		want   bool
	}{
		{name: "straight line", prefix: []byte{0xa5, 0x10}, want: true},
		{name: "forward branch", prefix: []byte{0xd0, 0}},
		{name: "backward branch", prefix: []byte{0xd0, 0xfe}},
		{name: "branch past return", prefix: []byte{0xd0, 0x30}},
		{name: "nested call", prefix: []byte{0x20, 0, 0xe2}},
		{name: "jump", prefix: []byte{0x4c, 0, 0xe2}},
		{name: "unofficial", prefix: []byte{0x1a}},
		{name: "instruction limit", prefix: bytes.Repeat([]byte{0xea}, 32)},
		{name: "return before store", prefix: []byte{0x60}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe100:], append(test.prefix, 0x8d, 0, 0xa0, 0x60))
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.Equal(t, test.want, ex.ramInputKind(callEntry{
				state: mem.Snapshot(),
				pc:    0xe100,
			}) != 0)
		})
	}
}

func requestedRAMInputs(ex *mappingExplorer, entry uint16) ramInputs {
	var inputs ramInputs
	for key, needs := range ex.ramNeeds {
		if key.Address == entry {
			inputs = inputs.union(needs)
		}
	}
	return inputs
}
