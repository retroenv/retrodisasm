package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestRegisterEqualitiesFollowTransfersAndWrites(t *testing.T) {
	regs := registers{}
	for _, opcode := range []byte{0xaa, 0xa8} {
		ins := flowInstruction{
			op: cpu6502.Opcodes[opcode],
		}
		regs = ins.apply(nil, mapper.Snapshot{}, regs)
	}
	assert.Equal(t, equalAX|equalAY|equalXY, regs.equal)
	for _, test := range []struct {
		opcode byte
		want   registerEqualities
	}{
		{opcode: 0xa9, want: equalXY},
		{opcode: 0x68, want: equalXY},
		{opcode: 0x29, want: equalXY},
		{opcode: 0x69, want: equalXY},
		{opcode: 0x4a, want: equalXY},
		{opcode: 0xa2, want: equalAY},
		{opcode: 0xba, want: equalAY},
		{opcode: 0xe8, want: equalAY},
		{opcode: 0xa0, want: equalAX},
		{opcode: 0x88, want: equalAX},
		{opcode: 0x46, want: equalAX | equalAY | equalXY},
		{opcode: 0x85, want: equalAX | equalAY | equalXY},
		{opcode: 0xc9, want: equalAX | equalAY | equalXY},
		{opcode: 0x18, want: equalAX | equalAY | equalXY},
	} {
		ins := flowInstruction{
			op: cpu6502.Opcodes[test.opcode],
		}
		result := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, test.want, result.equal, "opcode %02x", test.opcode)
	}
}

func TestRegisterEqualitiesAgreeWithInstructionResults(t *testing.T) {
	for _, values := range [][3]byte{{1, 1, 1}, {1, 1, 2}, {1, 2, 1}, {1, 2, 2}, {1, 2, 3}} {
		regs := registers{
			a:     fullyKnown(values[0]),
			x:     fullyKnown(values[1]),
			y:     fullyKnown(values[2]),
			carry: fullyKnown(1),
		}
		if values[0] == values[1] {
			regs.equal |= equalAX
		}
		if values[0] == values[2] {
			regs.equal |= equalAY
		}
		if values[1] == values[2] {
			regs.equal |= equalXY
		}
		regs.ram.write(0x10, fullyKnown(7))
		regs.stack = regs.stack.push(fullyKnown(5))
		for opcode, op := range cpu6502.Opcodes {
			if op.Instruction == nil || op.Instruction.Unofficial {
				continue
			}
			ins := flowInstruction{
				op:      op,
				operand: 0x10,
			}
			value := ins.value(nil, mapper.Snapshot{}, regs)
			result := ins.applyRegisters(regs, value)
			for _, pair := range []struct {
				flag        registerEqualities
				left, right knownByte
			}{
				{flag: equalAX, left: result.a, right: result.x},
				{flag: equalAY, left: result.a, right: result.y},
				{flag: equalXY, left: result.x, right: result.y},
			} {
				if result.equal&pair.flag == 0 {
					continue
				}
				assert.True(t, pair.left.known() && pair.right.known(), "opcode %02x", opcode)
				assert.Equal(t, pair.left, pair.right, "opcode %02x", opcode)
			}
		}
	}
}

func TestRegisterEqualitiesSurviveCallsAndJoins(t *testing.T) {
	caller := registers{
		equal: equalAX | equalAY | equalXY,
	}
	callee, missing := inheritRegisters(caller, 0)
	assert.Equal(t, dependency(0), missing)
	assert.Equal(t, registerEqualities(0), callee.equal)
	assert.Equal(t, caller.equal, composeRegisters(caller, callee).equal)
	needs := cpuDependency(entryA) | cpuDependency(entryX) | cpuDependency(entryY)
	callee, missing = inheritRegisters(caller, needs)
	assert.Equal(t, dependency(0), missing)
	assert.Equal(t, caller.equal, callee.equal)
	ins := flowInstruction{
		op: cpu6502.Opcodes[0xa0],
	}
	exit := ins.apply(nil, mapper.Snapshot{}, callee)
	returned := composeRegisters(caller, exit)
	assert.Equal(t, equalAX, returned.equal)
	joined := joinRegisters(caller, returned)
	assert.Equal(t, equalAX, joined.equal)
	assert.Equal(t, registerEqualities(0), joinRegisters(joined, registers{}).equal)
}

func TestUnknownRegistersDoNotImplyEquality(t *testing.T) {
	store := flowInstruction{
		op: cpu6502.Opcodes[0x99],
	}
	regs := store.withWriteIndex(registers{}, 3)
	assert.Equal(t, fullyKnown(3), regs.y)
	assert.Equal(t, knownByte{}, regs.a)
	assert.Equal(t, knownByte{}, regs.x)
}

func TestEqualRegistersSupplyKnownBitsAndEntryValues(t *testing.T) {
	regs := registers{
		a: knownByte{
			value: 0xa0,
			mask:  0xf0,
		},
		x: knownByte{
			value: 5,
			mask:  0x0f,
		},
		y:     knownByte{from: entryY},
		equal: equalAX | equalAY | equalXY,
	}
	resolved := normalizeRegisters(regs)
	assert.Equal(t, fullyKnown(0xa5), resolved.a)
	assert.Equal(t, resolved.a, resolved.x)
	assert.Equal(t, resolved.a, resolved.y)
	regs.a = knownByte{}
	regs.x = knownByte{}
	resolved = normalizeRegisters(regs)
	assert.Equal(t, knownByte{from: entryY}, resolved.a)
	assert.Equal(t, resolved.a, resolved.x)
	assert.Equal(t, resolved.a, resolved.y)
}
