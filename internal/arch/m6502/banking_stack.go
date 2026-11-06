package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const returnAddressInput dependency = 1 << 11

// stackConstants holds up to eight stack bytes. Unknown marks an overflow,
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
	if ex.requireReturnInputs(loc, regs.stack) {
		return
	}
	target, known := regs.stack.returnTarget()
	if !known || target != 0 && loc.context != rootContext && target == ex.summaries[loc.context].returnPC {
		ex.ret(loc, regs)
		return
	}
	regs.stack = regs.stack.pop().pop()
	if ex.followInlineReturn(loc, target, regs) {
		return
	}
	if !ex.isExecutable(target) {
		return
	}
	ex.markFlow(loc, target, mapper.EntryLocation)
	ex.jump(loc, target, regs)
}

func (ex *mappingExplorer) callStack(key callKey, site returnSite) callKey {
	if !site.tail && (site.inlineSize != 0 || key.inputs&returnAddressInput != 0) {
		address := site.pc - site.inlineSize - 1
		key.registers.stack = key.registers.stack.push(fullyKnown(byte(address >> 8))).push(fullyKnown(byte(address)))
		key.returnPC = site.pc
	}

	if site.tail && site.context != rootContext {
		key.returnPC = ex.summaries[site.context].returnPC
		key.savesStack = ex.summaries[site.context].savesStack
	}

	return key
}

// returnStackInputs requests the JSR return bytes when a pull reaches them.
// An unknown stack pointer cannot identify these bytes.
func (ex *mappingExplorer) returnStackInputs(work flowWork, ins flowInstruction) dependency {
	loc := work.location
	stack := work.registers.stack
	if loc.context == rootContext || stack.depth != 0 || stack.unknown {
		return 0
	}
	if ins.op.Instruction.Name != cpu6502.PlaName && ins.op.Instruction.Name != cpu6502.PlpName {
		return 0
	}
	summary := ex.summaries[loc.context]
	if summary.returnPC != 0 {
		return 0
	}

	return returnAddressInput &^ ex.needs[summary.entry]
}

// followInlineReturn resumes the caller when a helper has removed its JSR
// frame and jumps through a known pointer or returns through local pushes.
func (ex *mappingExplorer) followInlineReturn(loc flowLocation, target uint16, regs registers) bool {
	if !ex.consumedReturnAddress(loc, regs) {
		return false
	}
	if ex.isExecutable(target) {
		ex.recordReturn(loc, regs, target)
	}

	return true
}

func (ex *mappingExplorer) consumedReturnAddress(loc flowLocation, regs registers) bool {
	return loc.context != rootContext && regs.stack.depth == 0 && !regs.stack.unknown &&
		ex.summaries[loc.context].returnPC != 0
}

func (ex *mappingExplorer) tailReturnInputs(site returnSite, needs dependency) dependency {
	if site.context == rootContext || site.registers.stack.unknown || needs&returnAddressInput == 0 {
		return 0
	}
	if ex.summaries[site.context].returnPC != 0 {
		return 0
	}

	return returnAddressInput
}

func (ex *mappingExplorer) stopInlineCall(site returnSite) {
	address := site.pc - site.inlineSize - 3
	if physical, ok := ex.views.Mapping(site.state).Physical(address); ok {
		ex.inlineStops.Add(stopKey{
			physical: physical,
			address:  address,
		})
	}

	ex.trace(site.state).stops.Add(address)
	ex.addStop(flowLocation{
		context: site.context,
		state:   site.state,
		pc:      address,
	}, prgWindows)
}

// applyStack tracks local saves. JSR uses a separate stack. Jump targets
// keep the same CPU call frame. Inline operand readers also receive the
// return address. A balanced return keeps the caller's saves.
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

	if ins.mayWriteStack(regs) {
		return unknownStack()
	}
	return stack
}

// mayWriteStack checks the possible write range in each CPU RAM mirror.
// A zero-page index wraps within zero page.
func (ins flowInstruction) mayWriteStack(regs registers) bool {
	if !ins.writesRAM() {
		return false
	}
	if address, known := ins.address(regs); known {
		return address < 0x2000 && isStackRAM(address&0x7ff)
	}
	if ins.op.Addressing == cpu6502.ZeroPageXAddressing || ins.op.Addressing == cpu6502.ZeroPageYAddressing {
		return false
	}
	start, end, known := ins.indexedWriteRange(regs)
	if !known {
		return true
	}
	for _, first := range []uint32{0x100, 0x900, 0x1100, 0x1900} {
		if start < first+0x100 && end > first {
			return true
		}
	}

	return false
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
	low := st.values[st.depth-1]
	high := st.values[st.depth-2]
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

func (st stackConstants) resolve(caller registers) stackConstants {
	for i := range st.depth {
		st.values[i] = caller.resolve(st.values[i])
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
	return stackConstants{
		unknown: true,
	}
}

// isStackRAM reports whether a CPU RAM offset is in the stack page.
func isStackRAM(offset uint16) bool {
	return offset >= cpu6502.StackBase && offset < cpu6502.StackBase+0x100
}
