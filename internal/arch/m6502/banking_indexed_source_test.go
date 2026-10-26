package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestDeferredIndexedRAMLoads(t *testing.T) {
	for _, test := range []struct {
		name    string
		opcode  byte
		operand uint16
		address uint16
		index   valueSource
	}{
		{name: "CPU mirror wrap", opcode: 0xbd, operand: 0x7ff, address: 0, index: entryX},
		{name: "zero page wrap", opcode: 0xb5, operand: 0xff, address: 0, index: entryX},
		{name: "cartridge RAM", opcode: 0xbc, operand: 0x61ff, address: 0x6200, index: entryX},
		{name: "Y index", opcode: 0xb9, operand: 0x7ff, address: 0, index: entryY},
		{name: "zero page Y", opcode: 0xb6, operand: 0xff, address: 0, index: entryY},
	} {
		t.Run(test.name, func(t *testing.T) {
			regs := registers{
				x:   knownByte{from: entryX},
				y:   knownByte{from: entryY},
				ram: ramConstants{sources: true},
			}
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: test.operand,
			}
			value := ins.value(nil, mapper.Snapshot{}, regs)
			assert.True(t, value.from&indexedRAMSource != 0)
			assert.Equal(t, test.index, value.from.indexSource())
			var inputs valueInputs
			inputs.add(value.from)
			assert.Equal(t, cpuDependency(test.index), inputs.cpu)
			assert.Equal(t, ramInputs{}, inputs.ram)
			caller := registers{
				x: fullyKnown(1),
				y: fullyKnown(1),
			}
			offset, valid := ramAddress(test.address)
			assert.True(t, valid)
			caller.ram.write(offset, fullyKnown(0x42))
			assert.Equal(t, fullyKnown(0x42), caller.resolve(value))
			caller.x = knownByte{from: entryRAM + 0x10}
			caller.y = caller.x
			assert.Equal(t, knownByte{}, caller.resolve(value))
			caller.ram = ramConstants{sources: true}
			rebased := caller.resolve(value)
			assert.Equal(t, entryRAM+0x10, rebased.from.indexSource())
			inputs = valueInputs{}
			inputs.add(rebased.from)
			assert.Equal(t, ramInputs{zero: [4]uint64{1 << 0x10}}, inputs.ram)
		})
	}
}

func TestDeferredIndexedRAMRejectsChangedBytes(t *testing.T) {
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0xbd],
		operand: 0x200,
	}
	regs := registers{
		x:   knownByte{from: entryX},
		ram: ramConstants{sources: true},
	}
	assert.True(t, ins.indexedRAMSource(nil, mapper.Snapshot{}, regs) != noEntry)
	regs.ram.write(0x280, knownByte{})
	assert.Equal(t, noEntry, ins.indexedRAMSource(nil, mapper.Snapshot{}, regs))
	regs.ram = ramConstants{sources: true}
	regs.ram.supplied.add(0x280)
	assert.Equal(t, noEntry, ins.indexedRAMSource(nil, mapper.Snapshot{}, regs))
	regs.ram = ramConstants{sources: true}
	ins.operand = 0x1fff
	assert.Equal(t, noEntry, ins.indexedRAMSource(nil, mapper.Snapshot{}, regs))
	ins.operand = 0x7fff
	assert.Equal(t, noEntry, ins.indexedRAMSource(nil, mapper.Snapshot{}, regs))
}
