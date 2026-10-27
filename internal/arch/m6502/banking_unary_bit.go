package m6502

func (source valueSource) bitSource(bit byte) valueSource {
	if source.isUnary() {
		argument := source.unaryArgument()
		switch source.unaryOperation() {
		case unaryLeft:
			if bit < argument {
				return source.computedDependency()
			}
			bit -= argument

		case unaryRight:
			if int(bit)+int(argument) >= 8 {
				return source.computedDependency()
			}
			bit += argument

		case unaryBit:
			if bit == 0 {
				return source
			}

			return source.computedDependency()

		default:
			return source.computedDependency()
		}

		source &= sourceFieldMask
	}

	if source < entryA || source >= entryRAM+ramAddressCount {
		return source.computedDependency()
	}

	return unarySource | source | valueSource(bit)<<unaryArgumentShift | valueSource(unaryBit)<<unaryOperationShift
}

func (b knownByte) bit(index byte) knownByte {
	if index >= 8 {
		return fullyKnown(0)
	}
	bit := byte(1 << index)
	if b.mask&bit == 0 {
		return knownByte{
			from: b.from.bitSource(index),
		}
	}

	return fullyKnown(b.value >> index & 1)
}
