package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMCallWriteEffects(t *testing.T) {
	for _, test := range []struct {
		name       string
		opcode     byte
		address    uint16
		keepTarget bool
		keepOther  bool
	}{
		{name: "unknown value", opcode: 0x85, address: 0x14, keepOther: true},
		{name: "mirror", opcode: 0x8d, address: 0x814, keepOther: true},
		{name: "other byte", opcode: 0x85, address: 0x15, keepTarget: true, keepOther: true},
		{name: "mapper register", opcode: 0x8d, address: 0x8000, keepTarget: true, keepOther: true},
		{name: "unknown indexed write", opcode: 0x95, address: 0x14},
		{name: "unknown indirect write", opcode: 0x91, address: 0x14},
		{name: "memory increment", opcode: 0xe6, address: 0x14, keepOther: true},
		{name: "accumulator shift", opcode: 0x0a, keepTarget: true, keepOther: true},
		{name: "add", opcode: 0x65, address: 0x14, keepTarget: true, keepOther: true},
		{name: "subtract", opcode: 0xe5, address: 0x14, keepTarget: true, keepOther: true},
		{name: "or", opcode: 0x05, address: 0x14, keepTarget: true, keepOther: true},
		{name: "xor", opcode: 0x45, address: 0x14, keepTarget: true, keepOther: true},
		{name: "unknown indexed read", opcode: 0x75, address: 0x14, keepTarget: true, keepOther: true},
		{name: "unofficial instruction", opcode: 0x1a},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller := registers{}
			caller.ram.write(0x14, fullyKnown(3))
			caller.ram.write(0x40, fullyKnown(4))
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: test.address,
			}
			exit := ins.apply(nil, mapper.Snapshot{}, registers{})
			returned := composeRegisters(caller, exit)
			assert.Equal(t, test.keepTarget, returned.ram.read(0x14).known())
			assert.Equal(t, test.keepOther, returned.ram.read(0x40).known())
			// A nested call must report the same writes to the outer caller.
			nested := composeRegisters(registers{}, exit)
			assert.Equal(t, returned, composeRegisters(caller, nested))
		})
	}
}

func TestRAMCallWriteSetBounds(t *testing.T) {
	addresses := []byte{0, 63, 64, 127, 128, 191, 192, 255}
	var caller ramConstants
	for _, address := range addresses {
		caller.write(uint16(address), fullyKnown(address))
	}
	for _, changed := range addresses {
		var exit ramConstants
		exit.write(uint16(changed), knownByte{})
		returned := caller.afterCall(exit)
		for _, address := range addresses {
			assert.Equal(t, address != changed, returned.read(uint16(address)).known())
		}
	}
}

func TestRAMCallPartialValuesAndUnknownWrites(t *testing.T) {
	var caller, exit ramConstants
	caller.write(0x14, fullyKnown(0x35))
	caller.write(0x15, fullyKnown(0x42))
	partial := knownByte{
		value: 0x30,
		mask:  0xf0,
	}
	exit.write(0x14, partial)
	returned := caller.afterCall(exit)
	assert.Equal(t, partial, returned.read(0x14))
	assert.Equal(t, fullyKnown(0x42), returned.read(0x15))
	exit = unknownRAM()
	exit.write(0x14, fullyKnown(7))
	returned = caller.afterCall(exit)
	assert.Equal(t, fullyKnown(7), returned.read(0x14))
	assert.Equal(t, knownByte{}, returned.read(0x15))
}

func TestRAMCallJoinedWrites(t *testing.T) {
	var caller, left, right ramConstants
	caller.write(0x14, fullyKnown(1))
	caller.write(0x15, fullyKnown(2))
	caller.write(0x16, fullyKnown(3))
	left.write(0x14, fullyKnown(7))
	right.write(0x15, knownByte{})
	returned := caller.afterCall(left.join(right))
	assert.Equal(t, knownByte{}, returned.read(0x14))
	assert.Equal(t, knownByte{}, returned.read(0x15))
	assert.Equal(t, fullyKnown(3), returned.read(0x16))
}

func TestRAMCallKeepsAllWrites(t *testing.T) {
	var caller, exit ramConstants
	caller.write(0x14, fullyKnown(1))
	for address := byte(0x14); address < 0x24; address++ {
		exit.write(uint16(address), fullyKnown(2))
	}
	returned := caller.afterCall(exit)
	assert.Equal(t, fullyKnown(2), returned.read(0x14))
	assert.Equal(t, fullyKnown(2), returned.read(0x23))
}
