package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestComputedScalarReturnResolvesCaller(t *testing.T) {
	for _, opcode := range []byte{0x0a, 0x4a} {
		ins := flowInstruction{
			op: cpu6502.Opcodes[opcode],
		}
		source := knownByte{
			from: entryX,
		}
		value := ins.shiftAccumulator(source)
		value = ins.shiftAccumulator(value)
		exit := registers{
			a: value,
		}
		assert.Equal(t, valueInputs{}, exit.derivedReturnInputs())
		for concrete := range 256 {
			caller := registers{
				x: fullyKnown(byte(concrete)),
			}
			want := ins.shiftAccumulator(caller.x)
			want = ins.shiftAccumulator(want)
			assert.Equal(t, want, composeRegisters(caller, exit).a)
		}
	}
}

func TestComputedCounterReturnResolvesCallerRAM(t *testing.T) {
	for delta := range 256 {
		input := knownByte{
			from: entryRAM + 0x210,
		}
		exit := registers{
			x: input.add(byte(delta)),
		}
		assert.Equal(t, valueInputs{}, exit.derivedReturnInputs())
		for concrete := range 256 {
			caller := registers{}
			caller.ram.write(0x210, fullyKnown(byte(concrete)))
			assert.Equal(t, fullyKnown(byte(concrete+delta)), composeRegisters(caller, exit).x)
		}
	}
}

func TestComputedInputKeepsOpaqueReads(t *testing.T) {
	for _, source := range []valueSource{
		derivedInput | entryY,
		indexedRAMSource | indexedZeroPage | entryY<<indexSourceShift | 0x10,
		indexedRAMSource | indexedCPURAM | entryY<<indexSourceShift | 0x200,
	} {
		input := knownByte{
			from: source,
		}
		for _, operation := range []unaryOperation{unaryAdd, unaryLeft, unaryRight} {
			computed := computedTestValue(input, operation, 1)
			assert.Equal(t, derivedInput|entryY, computed.from)
			caller := registers{
				y: fullyKnown(3),
			}
			caller.ram.write(0x13, fullyKnown(0x77))
			assert.Equal(t, knownByte{}, caller.resolve(computed))
			assert.False(t, registerEqualities(0).sameEntry(computed.from, computed.from))
		}
	}
}

func TestComputedInputsComposeAcrossFrames(t *testing.T) {
	for _, operation := range []unaryOperation{unaryAdd, unaryLeft, unaryRight} {
		input := knownByte{
			from: entryA,
		}
		middle := registers{
			x: computedTestValue(input, operation, 2),
		}
		input.from = entryX
		exit := registers{
			y: computedTestValue(input, operation, 3),
		}
		composed := composeRegisters(middle, exit)
		assert.Equal(t, entryA, composed.y.from.inputSource())
		assert.Equal(t, valueInputs{}, composed.derivedReturnInputs())
		assert.False(t, registerEqualities(0).sameEntry(composed.y.from, composed.y.from))
		for value := range 256 {
			outer := registers{
				a: fullyKnown(byte(value)),
			}
			want := computedTestValue(outer.a, operation, 2)
			want = computedTestValue(want, operation, 3)
			assert.Equal(t, want, composeRegisters(outer, composed).y)
		}
	}
}

func TestComputedMixedOperationsKeepDependency(t *testing.T) {
	input := knownByte{
		from: entryX,
	}
	shifted := input.shift(unaryLeft, 1)
	computed := shifted.add(3)
	assert.Equal(t, derivedInput|entryX, computed.from)
	exit := registers{
		a: computed,
	}
	assert.Equal(t, cpuDependency(entryX), exit.derivedReturnInputs().cpu)
}

func TestComputedInputKeepsPartialCallerBits(t *testing.T) {
	input := knownByte{
		from: entryX,
	}
	caller := registers{
		x: knownByte{
			value: 0x40,
			mask:  0xfe,
		},
	}
	assert.Equal(t, caller.x.add(1), caller.resolve(input.add(1)))
	assert.Equal(t, caller.x.shift(unaryLeft, 2), caller.resolve(input.shift(unaryLeft, 2)))
}

func TestComputedInputSimplifiesIdentityAndZero(t *testing.T) {
	input := knownByte{
		from: entryX,
	}
	assert.Equal(t, input, input.add(0))
	assert.Equal(t, entryX, input.add(128).add(128).from)
	assert.Equal(t, fullyKnown(0), input.shift(unaryLeft, 7).shift(unaryLeft, 1))
	assert.Equal(t, fullyKnown(0), input.shift(unaryRight, 8))
}

func TestComputedShiftReturnKeepsCarry(t *testing.T) {
	for _, opcode := range []byte{0x0a, 0x4a} {
		ins := flowInstruction{
			op: cpu6502.Opcodes[opcode],
		}
		for count := 1; count <= 9; count++ {
			exit := registers{
				a: knownByte{
					from: entryA,
				},
			}
			for range count {
				exit = ins.apply(nil, mapper.Snapshot{}, exit)
			}
			for value := range 256 {
				caller := registers{
					a: fullyKnown(byte(value)),
				}
				want := caller
				for range count {
					want = ins.apply(nil, mapper.Snapshot{}, want)
				}
				returned := composeRegisters(caller, exit)
				assert.Equal(t, want.carry, returned.carry)
				assert.Equal(t, want.a, returned.a)
			}
		}
	}
}

func TestComputedBitExtractionResolvesCaller(t *testing.T) {
	input := knownByte{
		from: entryA,
	}
	for _, operation := range []unaryOperation{unaryAdd, unaryLeft, unaryRight} {
		for count := byte(1); count <= 8; count++ {
			computed := computedTestValue(input, operation, count)
			for bit := range byte(8) {
				value := computed.bit(bit)
				for concrete := range 256 {
					caller := registers{
						a: fullyKnown(byte(concrete)),
					}
					if value.from&derivedInput != 0 {
						assert.Equal(t, entryA, value.from.inputSource())
						assert.Equal(t, knownByte{}, caller.resolve(value))
						continue
					}
					want := computedTestValue(caller.a, operation, count).bit(bit)
					assert.Equal(t, want, caller.resolve(value))
				}
			}
		}
	}
}

func computedTestValue(value knownByte, operation unaryOperation, argument byte) knownByte {
	if operation == unaryAdd {
		return value.add(argument)
	}

	return value.shift(operation, argument)
}
