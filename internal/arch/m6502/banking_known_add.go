package m6502

// addKnownBits keeps the bits that have the same sum for all possible inputs.
// Carries at the minimum and maximum inputs bound each carry bit.
func (b knownByte) addKnownBits(delta byte) knownByte {
	minimum := b.value + delta
	maximumValue := b.value | ^b.mask
	maximum := maximumValue + delta
	uncertainCarry := minimum ^ maximum ^ b.value ^ maximumValue
	mask := b.mask &^ uncertainCarry

	return knownByte{
		value: minimum & mask,
		mask:  mask,
	}
}
