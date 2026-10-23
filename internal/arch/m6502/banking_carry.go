package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

func (ins flowInstruction) carryValue(before registers, value knownByte) knownByte {
	switch ins.op.Instruction.Name {
	case cpu6502.ClcName:
		return fullyKnown(0)
	case cpu6502.SecName:
		return fullyKnown(1)

	case cpu6502.AdcName, cpu6502.SbcName:
		_, carry := addKnown(before.a, value, before.carry, ins.op.Instruction.Name == cpu6502.SbcName)
		return carry

	case cpu6502.CmpName:
		return compareCarry(before.a, value)
	case cpu6502.CpxName:
		return compareCarry(before.x, value)
	case cpu6502.CpyName:
		return compareCarry(before.y, value)

	case cpu6502.AslName, cpu6502.LsrName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			value = before.a
		}
		bit := byte(1)
		if ins.op.Instruction.Name == cpu6502.AslName {
			bit = 0x80
		}
		if value.mask&bit == 0 {
			return knownByte{}
		}
		if value.value&bit != 0 {
			return fullyKnown(1)
		}
		return fullyKnown(0)

	case cpu6502.RolName, cpu6502.RorName, cpu6502.PlpName, cpu6502.RtiName:
		return knownByte{}
	default:
		return before.carry
	}
}

// addKnown applies binary ADC or SBC. The NES CPU does not use decimal mode.
func addKnown(left, right, carry knownByte, subtract bool) (knownByte, knownByte) {
	if !left.known() || !right.known() || !carry.known() {
		return knownByte{}, knownByte{}
	}
	value := right.value
	if subtract {
		value = ^value
	}
	sum := uint16(left.value) + uint16(value) + uint16(carry.value)
	return fullyKnown(byte(sum)), fullyKnown(byte(sum >> 8))
}

func compareCarry(left, right knownByte) knownByte {
	if !left.known() || !right.known() {
		return knownByte{}
	}
	if left.value >= right.value {
		return fullyKnown(1)
	}
	return fullyKnown(0)
}
