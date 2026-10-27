package m6502

type unaryOperation valueSource

const (
	unaryAdd unaryOperation = iota
	unaryLeft
	unaryRight
	unaryBit
)

// unarySource uses a separate format from indexed RAM sources.
const (
	unarySource         valueSource = 1 << 30
	unaryArgumentShift              = 14
	unaryOperationShift             = 22
)

func (source valueSource) isUnary() bool {
	return source&indexedRAMSource == 0 && source&unarySource != 0
}

func (source valueSource) unaryOperation() unaryOperation {
	return unaryOperation(source >> unaryOperationShift & 3)
}

func (source valueSource) unaryArgument() byte {
	return byte(source >> unaryArgumentShift)
}

func (source valueSource) computed(operation unaryOperation, argument byte) valueSource {
	if argument == 0 {
		return source
	}
	if source.isUnary() {
		if source.unaryOperation() != operation {
			return source.computedDependency()
		}
		argument = combineUnaryArgument(operation, source.unaryArgument(), argument)
		source &= sourceFieldMask
	}

	if !source.isInput() {
		return source.computedDependency()
	}
	if argument == 0 {
		return source
	}

	return unaryValue(source, operation, argument)
}

func (source valueSource) computedDependency() valueSource {
	input := source.inputSource()
	if !input.isInput() {
		return noEntry
	}

	return derivedInput | input
}

func (b knownByte) shift(operation unaryOperation, count byte) knownByte {
	if count >= 8 {
		return fullyKnown(0)
	}
	result := knownByte{
		value: b.value << count,
		mask:  b.mask<<count | byte(1<<count-1),
	}
	if operation == unaryRight {
		result.value = b.value >> count
		result.mask = b.mask>>count | ^byte(0xff>>count)
	}

	if !result.known() {
		result.from = b.from.computed(operation, count)
	}

	return result
}

func (regs registers) resolveUnary(source valueSource) knownByte {
	value := regs.resolve(knownByte{
		from: source & sourceFieldMask,
	})
	argument := source.unaryArgument()
	switch source.unaryOperation() {
	case unaryAdd:
		return value.add(argument)
	case unaryLeft, unaryRight:
		return value.shift(source.unaryOperation(), argument)
	case unaryBit:
		return value.bit(argument)
	default:
		return knownByte{}
	}
}

// unaryValue encodes an operation and its argument on an input source.
func unaryValue(source valueSource, operation unaryOperation, argument byte) valueSource {
	return unarySource | source | valueSource(argument)<<unaryArgumentShift | valueSource(operation)<<unaryOperationShift
}

func combineUnaryArgument(operation unaryOperation, first, second byte) byte {
	if operation == unaryAdd {
		return first + second
	}

	return byte(min(int(first)+int(second), 8))
}

// comparisonDependency requests a scalar expression before a comparison
// loses its source. The comparison flags cannot use the scalar expression.
func comparisonDependency(left, right knownByte) valueSource {
	for _, value := range []knownByte{left, right} {
		if value.from.isUnary() {
			return value.from.computedDependency()
		}
	}

	return noEntry
}
