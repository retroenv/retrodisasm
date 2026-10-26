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

	case cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			value = before.a
		}

		left := ins.op.Instruction.Name == cpu6502.AslName || ins.op.Instruction.Name == cpu6502.RolName
		return shiftCarry(value, left)

	case cpu6502.PlpName, cpu6502.RtiName:
		return knownByte{}
	default:
		return before.carry
	}
}

// shiftCarry reads the bit that a shift or rotation moves into carry.
func shiftCarry(value knownByte, left bool) knownByte {
	bit := byte(1)
	if left {
		bit = 0x80
	}

	if value.mask&bit == 0 {
		return knownByte{}
	}
	if value.value&bit != 0 {
		return fullyKnown(1)
	}
	return fullyKnown(0)
}

// rotateKnown moves carry into the free bit. The result keeps each known bit
// even when other input bits are unknown.
func rotateKnown(value, carry knownByte, left bool) knownByte {
	if left {
		return knownByte{
			value: value.value<<1 | carry.value&1,
			mask:  value.mask<<1 | carry.mask&1,
		}
	}
	return knownByte{
		value: value.value>>1 | (carry.value&1)<<7,
		mask:  value.mask>>1 | (carry.mask&1)<<7,
	}
}

// addKnown applies binary ADC or SBC. The NES CPU does not use decimal mode.
func addKnown(left, right, carry knownByte, subtract bool) (knownByte, knownByte) {
	if !left.known() || !right.known() || !carry.known() {
		return addPartialKnown(left, right, carry, subtract)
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
