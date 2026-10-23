package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// stackConstants holds up to eight local saves. Unknown marks an overflow,
// underflow, direct stack write, or stack-pointer change. Later pushes can
// still provide known values, but a return cannot preserve the caller's saves.
type stackConstants struct {
	values  [8]knownByte
	depth   uint8
	unknown bool
}

// followReturn uses two known local pushes as an RTS target. RTS pulls the
// low byte first and adds one. Other returns use the function summary.
func (ex *mappingExplorer) followReturn(loc flowLocation, regs registers) {
	target, known := regs.stack.returnTarget()
	if !known || target != 0 && loc.context != rootContext && target == ex.summaries[loc.context].returnPC {
		ex.ret(loc, regs)
		return
	}
	regs.stack = regs.stack.pop().pop()
	if !ex.isExecutable(target) {
		return
	}
	ex.mark(loc.state, target, mapper.EntryLocation)
	ex.jump(loc, target, regs)
}

// applyStack tracks local saves. Calls use a separate stack. Inline operand
// readers also receive the return address. A balanced return keeps the caller's saves.
func (ins flowInstruction) applyStack(regs registers) stackConstants {
	stack := regs.stack
	if ins.op.Addressing == cpu6502.AccumulatorAddressing {
		return stack
	}
	switch ins.op.Instruction.Name {
	case cpu6502.PhaName:
		return stack.push(regs.a)
	case cpu6502.PhpName:
		return stack.push(knownByte{})
	case cpu6502.PlaName, cpu6502.PlpName:
		return stack.pop()
	case cpu6502.TxsName:
		return unknownStack()
	}
	if ins.op.WritesMemory(cpu6502.MemoryWriteInstructions) ||
		ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions) {

		address, known := ins.address(regs)
		if !known || address < 0x2000 && address&0x7ff >= 0x100 && address&0x7ff < 0x200 {
			return unknownStack()
		}
	}
	return stack
}

func (st stackConstants) push(value knownByte) stackConstants {
	if int(st.depth) == len(st.values) {
		st = unknownStack()
	}
	st.values[st.depth] = value
	st.depth++
	return st
}

func (st stackConstants) pop() stackConstants {
	if st.depth == 0 {
		st.unknown = true
		return st
	}
	st.depth--
	st.values[st.depth] = knownByte{}
	return st
}

func (st stackConstants) peek() knownByte {
	if st.depth == 0 {
		return knownByte{}
	}
	return st.values[st.depth-1]
}

func (st stackConstants) returnTarget() (uint16, bool) {
	if st.depth < 2 {
		return 0, false
	}
	low, high := st.values[st.depth-1], st.values[st.depth-2]
	if !low.known() || !high.known() {
		return 0, false
	}
	return (uint16(low.value) | uint16(high.value)<<8) + 1, true
}

func (st stackConstants) afterCall(exit stackConstants) stackConstants {
	if exit.unknown || exit.depth != 0 {
		return unknownStack()
	}
	return st
}

func (st stackConstants) join(other stackConstants) stackConstants {
	if st.depth != other.depth {
		return unknownStack()
	}
	st.unknown = st.unknown || other.unknown
	for i := range st.depth {
		st.values[i] = joinKnown(st.values[i], other.values[i])
	}
	return st
}

func unknownStack() stackConstants {
	return stackConstants{unknown: true}
}
