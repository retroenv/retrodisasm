package m6502

// addPartialKnown uses the input bounds to find each possible carry bit.
// The output keeps a bit only when both inputs and its carry are fixed.
func addPartialKnown(left, right, carry knownByte, subtract bool) (knownByte, knownByte) {
	if subtract {
		right.value = ^right.value & right.mask
	}

	minimum := uint16(left.value) + uint16(right.value) + uint16(carry.value&1)
	maximum := uint16(left.value|^left.mask) + uint16(right.value|^right.mask) + uint16((carry.value|^carry.mask)&1)
	mask := left.mask & right.mask &^ byte(minimum^maximum)
	result := knownByte{
		value: byte(minimum) & mask,
		mask:  mask,
	}
	if minimum>>8 != maximum>>8 {
		return result, knownByte{}
	}

	return result, fullyKnown(byte(minimum >> 8))
}
