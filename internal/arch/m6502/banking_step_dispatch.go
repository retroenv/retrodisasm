package m6502

func (ex *mappingExplorer) splitDispatchIndex(loc flowLocation, table splitDispatch, regs registers) knownByte {
	if table.indexStep == 0 {
		return table.index(regs)
	}

	loc.pc = table.start
	var index knownByte
	found := false
	for _, branch := range []bool{false, true} {
		loc.branch = branch
		for _, speculative := range []bool{false, true} {
			loc.speculative = speculative
			before, ok := ex.seen[loc]
			if !ok {
				continue
			}
			value := table.index(before)
			if found {
				index = joinKnown(index, value)
			} else {
				index = value
				found = true
			}
		}
	}

	return steppedTableIndex(index, table.indexStep)
}

func (table splitDispatch) index(regs registers) knownByte {
	if table.load == 0xb9 || table.load == 0xbe {
		return regs.y
	}

	return regs.x
}

func steppedTableIndex(index knownByte, step int8) knownByte {
	parity := byte(0)
	if step < 0 {
		parity = 1
	}

	if index.mask&1 == 0 || index.value&1 != parity {
		return knownByte{}
	}
	index.value &^= 1

	return index
}

// steppedPointerTableSources uses the even index of each word. The two loads
// can use one index step between their stores.
func steppedPointerTableSources(code []byte, pointer uint16) (uint16, uint16, int8, bool) {
	first, dest1, remaining, ok := tableByteSource(code)
	if !ok {
		return 0, 0, 0, false
	}
	remaining, step, ok := pointerTableStep(code[0], remaining)
	if !ok {
		return 0, 0, 0, false
	}
	second, dest2, remaining, ok := tableByteSource(remaining)
	if !ok || len(remaining) != 0 || step != 0 && (first != second || first == 0xffff) {
		return 0, 0, 0, false
	}
	if step > 0 {
		second++
	} else if step < 0 {
		first++
	}

	highPointer := pointer&0xff00 | uint16(byte(pointer+1))
	if dest1 == highPointer && dest2 == pointer {
		first, second = second, first
		dest1, dest2 = dest2, dest1
	}

	if dest1 != pointer || dest2 != highPointer {
		return 0, 0, 0, false
	}
	return first, second, step, true
}

func pointerTableStep(load byte, code []byte) ([]byte, int8, bool) {
	if len(code) == 0 {
		return nil, 0, false
	}
	if code[0] == load {
		return code, 0, true
	}
	if len(code) < 2 || code[1] != load {
		return nil, 0, false
	}
	var increment, decrement byte
	switch load {
	case 0xbd, 0xbc:
		increment = 0xe8
		decrement = 0xca

	case 0xb9, 0xbe:
		increment = 0xc8
		decrement = 0x88

	default:
		return nil, 0, false
	}

	switch code[0] {
	case increment:
		return code[1:], 1, true
	case decrement:
		return code[1:], -1, true
	default:
		return nil, 0, false
	}
}
