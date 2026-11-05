package m6502

import (
	"iter"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

func (ex *mappingExplorer) splitDispatchIndex(loc flowLocation, table splitDispatch, regs registers) knownByte {
	if table.indexStep == 0 {
		return tableLoadIndex(regs, table.load)
	}

	var index knownByte
	found := false
	for before := range ex.seenVariants(loc, table.start) {
		value := tableLoadIndex(before, table.load)
		if found {
			index = joinKnown(index, value)
		} else {
			index = value
			found = true
		}
	}

	return steppedTableIndex(index, table.indexStep)
}

// seenVariants yields the recorded registers of each flow at pc in the
// state of loc. The flows differ only in their branch and speculative flags.
func (ex *mappingExplorer) seenVariants(loc flowLocation, pc uint16) iter.Seq[registers] {
	return func(yield func(registers) bool) {
		loc.pc = pc
		for _, branch := range []bool{false, true} {
			loc.branch = branch
			for _, speculative := range []bool{false, true} {
				loc.speculative = speculative
				regs, found := ex.seen[loc]
				if found && !yield(regs) {
					return
				}
			}
		}
	}
}

// tableLoadIndex returns the index register of an indexed table load.
func tableLoadIndex(regs registers, load byte) knownByte {
	if loadIndexesY(load) {
		return regs.y
	}
	return regs.x
}

// loadIndexesY reports whether an indexed table load uses the Y register.
func loadIndexesY(load byte) bool {
	return cpu6502.Opcodes[load].Addressing == cpu6502.AbsoluteYAddressing
}

// steppedTableIndex returns the table offset of the word that a stepped
// dispatcher reads. An increment needs an even index and a decrement needs an
// odd index. A known index with the other low bit gives a known odd offset.
// An unknown low bit stays unknown.
func steppedTableIndex(index knownByte, step int8) knownByte {
	parity := byte(0)
	if step < 0 {
		parity = 1
	}

	if index.mask&1 != 0 && index.value&1 != parity {
		return knownByte{
			value: 1,
			mask:  1,
		}
	}
	index.value &^= 1

	return index
}

// wordAligned reports whether a table offset is known to be even.
func wordAligned(index knownByte) bool {
	return index.mask&1 != 0 && index.value&1 == 0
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

	highPointer := samePageNext(pointer)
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
	case opcodeLdaAbsoluteX, opcodeLdyAbsoluteX:
		increment = opcodeInx
		decrement = opcodeDex

	case opcodeLdaAbsoluteY, opcodeLdxAbsoluteY:
		increment = opcodeIny
		decrement = opcodeDey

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
