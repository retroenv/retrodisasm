package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// loopCursor identifies a known ROM read position of one loop origin.
type loopCursor struct {
	origin   loopOrigin
	position int
}

// counterLoop is the address range of a counter loop in one code context.
// start is the target of the back edge, and end is the address of the back
// edge.
type counterLoop struct {
	context    int
	start, end uint16
}

// loopBodyIndex records the use of the X and Y registers in a loop body.
// Element 0 is for X, element 1 is for Y.
type loopBodyIndex struct {
	steps   [2]flowInstruction
	counts  [2]int
	writes  [2]bool
	changes [2]bool
	exits   [2]bool
}

// inlineLoopPath keeps known ROM read positions separate in a return-address
// reader or a stream dispatcher. The normal exploration budget still applies.
func (ex *mappingExplorer) inlineLoopPath(loc, next flowLocation, regs registers) branchPath {
	if next.pc > loc.pc {
		return next.path
	}
	var cursor int
	var known bool
	if ex.consumedReturnAddress(loc, regs) {
		cursor, known = ex.inlineROMCursor(loc.state, next.pc, regs)
	} else {
		cursor, known = ex.dispatchROMCursor(next, regs)
	}

	if !known {
		return next.path
	}

	return ex.cursorLoopPath(loc, cursor, next.path)
}

func (ex *mappingExplorer) cursorLoopPath(loc flowLocation, position int, fallback branchPath) branchPath {
	origin, mapped := ex.loopOriginOf(loc)
	if !mapped {
		return fallback
	}
	key := loopCursor{
		origin:   origin,
		position: position,
	}
	if path, exists := ex.loopCursorPaths[key]; exists {
		return path
	}
	base, ok := ex.allocateLoopPaths()
	if !ok {
		return fallback
	}
	if ex.loopCursorPaths == nil {
		ex.loopCursorPaths = make(map[loopCursor]branchPath)
	}

	ex.loopCursorPaths[key] = base

	return ex.localLoopPath(base, loc.context)
}

func (ex *mappingExplorer) counterIndexPath(origin loopOrigin, value byte, fallback branchPath) branchPath {
	paths := ex.originLoopPaths(origin)
	if paths == nil {
		return fallback
	}

	path := paths.base + (branchPath(value)+1)*2

	return ex.localLoopPath(path, origin.context)
}

// recordCounterLoop records the address range of the loop of a counter path.
func (ex *mappingExplorer) recordCounterLoop(path branchPath, loc, next flowLocation) {
	if ex.counterLoops == nil {
		ex.counterLoops = make(map[branchPath]counterLoop)
	}

	ex.counterLoops[path] = counterLoop{
		context: loc.context,
		start:   next.pc,
		end:     loc.pc,
	}
}

// loopEntryPath returns the path of an edge to the start of a counter loop.
// An edge from outside the loop starts a new run of the loop. This run must
// not continue on the counter path of the last iteration of an earlier run,
// because that path joins the new counter value with the old value.
func (ex *mappingExplorer) loopEntryPath(loc, next flowLocation) branchPath {
	loop, ok := ex.counterLoops[next.path]
	if !ok || next.pc != loop.start || loc.context != loop.context ||
		loop.start <= loc.pc && loc.pc <= loop.end {

		return next.path
	}

	return 0
}

func (ex *mappingExplorer) localLoopPath(path branchPath, context int) branchPath {
	if ex.localLoopPaths == nil {
		ex.localLoopPaths = make(map[branchPath]int)
	}

	ex.localLoopPaths[path] = context

	return path
}

// counterLoopPath keeps known counters separate for variable RAM writes and
// record calls. A callee can update a counter that the loop reads from RAM.
func (ex *mappingExplorer) counterLoopPath(loc, next flowLocation, regs registers) branchPath {
	if next.pc >= loc.pc {
		return next.path
	}
	input, ok := ex.counterLoopInput(loc)
	if !ok || !isCounterSource(input) {
		input, ok = ex.bodyCounterStep(loc, next.pc)
	}

	if !ok {
		return next.path
	}
	var value knownByte
	switch input.op.Instruction.Name {
	case cpu6502.InxName, cpu6502.DexName:
		value = regs.x
	case cpu6502.InyName, cpu6502.DeyName:
		value = regs.y

	case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
		address, access := ex.mem.RAM(loc.state, input.operand)
		if access&mapper.RAMRead == 0 {
			return next.path
		}
		value = regs.ram.read(address)

	default:
		return next.path
	}

	if !value.known() || !ex.counterRAMLoop(loc, next.pc) {
		return next.path
	}
	origin, mapped := ex.loopOriginOf(loc)
	if !mapped {
		return next.path
	}

	path := ex.counterIndexPath(origin, value.value, next.path)
	if path != next.path {
		ex.recordCounterLoop(path, loc, next)
	}

	return path
}

// bodyCounterStep returns the step of an index register in a loop body that
// does not end with the step. The body must step the register once and write
// RAM with an index from this register. The step must end the loop through a
// zero test, directly or after a compare with an immediate value, so that
// the loop has a known bound. A load or transfer to the register makes the
// step unknown.
func (ex *mappingExplorer) bodyCounterStep(loc flowLocation, start uint16) (flowInstruction, bool) {
	var body loopBodyIndex
	pc := start
	for count := 0; count < plausibleInstructions && pc < loc.pc; count++ {
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || ins.op.Instruction.Unofficial || leavesLinearCode(ins) {
			return flowInstruction{}, false
		}

		next := pc + uint16(ins.size)
		if register, step := body.add(ins); step {
			body.exits[register] = ex.counterExit(loc, start, next, register)
		}

		pc = next
	}

	if pc != loc.pc {
		return flowInstruction{}, false
	}

	return body.counter()
}

// counterExit reports whether the code after a counter step leaves the loop
// body through a zero test of the counter. A compare of the counter with an
// immediate value can come before the test.
func (ex *mappingExplorer) counterExit(loc flowLocation, start, pc uint16, register int) bool {
	ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
	if !ok {
		return false
	}
	compare := cpu6502.CpxName
	if register == 1 {
		compare = cpu6502.CpyName
	}

	if ins.op.Instruction.Name == compare && ins.op.Addressing == cpu6502.ImmediateAddressing {
		pc += uint16(ins.size)
		if ins, ok = readFlowInstruction(ex.mem, loc.state, pc); !ok {
			return false
		}
	}

	if ins.op.Instruction.Name != cpu6502.BeqName && ins.op.Instruction.Name != cpu6502.BneName {
		return false
	}
	target := ins.branchTarget(pc + uint16(ins.size))

	return target < start || target > loc.pc
}

// add records an instruction of the loop body. It returns the register of
// a counter step.
func (body *loopBodyIndex) add(ins flowInstruction) (int, bool) {
	register := -1
	switch ins.op.Instruction.Name {
	case cpu6502.InxName, cpu6502.DexName:
		register = 0
	case cpu6502.InyName, cpu6502.DeyName:
		register = 1
	case cpu6502.LdxName, cpu6502.TaxName, cpu6502.TsxName:
		body.changes[0] = true
	case cpu6502.LdyName, cpu6502.TayName:
		body.changes[1] = true
	}

	if ins.writesRAM() {
		switch ins.op.Addressing {
		case cpu6502.AbsoluteXAddressing, cpu6502.ZeroPageXAddressing:
			body.writes[0] = true
		case cpu6502.AbsoluteYAddressing, cpu6502.ZeroPageYAddressing:
			body.writes[1] = true
		}
	}

	if register < 0 {
		return 0, false
	}

	body.steps[register] = ins
	body.counts[register]++

	return register, true
}

// counter returns the step of the register that counts the loop.
func (body *loopBodyIndex) counter() (flowInstruction, bool) {
	for register := range body.steps {
		if body.counts[register] == 1 && body.writes[register] && body.exits[register] && !body.changes[register] {
			return body.steps[register], true
		}
	}

	return flowInstruction{}, false
}

func (ex *mappingExplorer) counterLoopInput(loc flowLocation) (flowInstruction, bool) {
	if loc.pc >= 3 {
		compare, known := readFlowInstruction(ex.mem, loc.state, loc.pc-2)
		if known && compare.op.Addressing == cpu6502.ImmediateAddressing {
			step, ok := readFlowInstruction(ex.mem, loc.state, loc.pc-3)
			if ok && counterMatchesCompare(step, compare) {
				return step, true
			}
			if load, ok := ex.ramCounterLoad(loc, compare); ok {
				return load, true
			}
		}
	}

	if loc.pc == 0 {
		return flowInstruction{}, false
	}
	step, ok := readFlowInstruction(ex.mem, loc.state, loc.pc-1)

	return step, ok && step.size == 1
}

func (ex *mappingExplorer) counterRAMLoop(loc flowLocation, pc uint16) bool {
	for count := 0; count < plausibleInstructions && pc < loc.pc; count++ {
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || ins.op.Instruction.Unofficial {
			return false
		}
		if ins.op.Instruction.Name == cpu6502.JsrName && ex.preservesRAMRecord(loc.state, ins.operand) {
			return true
		}
		if ins.writesRAM() {
			switch ins.op.Addressing {
			case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
				return true

			case cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing,
				cpu6502.ZeroPageXAddressing, cpu6502.ZeroPageYAddressing:

				if _, access := ex.mem.RAM(loc.state, ins.operand); access&mapper.RAMWrite != 0 {
					return true
				}
			}
		}

		pc += uint16(ins.size)
	}

	return false
}

func (ex *mappingExplorer) ramCounterLoad(loc flowLocation, compare flowInstruction) (flowInstruction, bool) {
	name := counterCompareLoad(compare.op.Instruction.Name)
	if name == "" {
		return flowInstruction{}, false
	}
	for _, size := range []int{2, 3} {
		if int(loc.pc) < 2+size {
			continue
		}
		pc := loc.pc - uint16(2+size)
		load, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || load.size != size || load.op.Instruction.Name != name {
			continue
		}
		switch load.op.Addressing {
		case cpu6502.ZeroPageAddressing, cpu6502.AbsoluteAddressing:
			return load, true
		}
	}

	return flowInstruction{}, false
}

// inlineROMCursor returns the ROM position of the next load in a return
// address reader. The scan applies the register and RAM operations before
// the load, and it continues after a branch. The position only separates the
// loop iterations, so that each iteration keeps a known read index. The scan
// continues in the called function of a direct call, because a reader can
// load its bytes in a helper. Other jumps, returns, and stack operations end
// the scan.
func (ex *mappingExplorer) inlineROMCursor(state mapper.Snapshot, pc uint16, regs registers) (int, bool) {
	for range 8 {
		ins, ok := readFlowInstruction(ex.mem, state, pc)
		if ok && ins.op.Instruction.Name == cpu6502.JsrName {
			pc = ins.operand
			continue
		}
		if !ok || !inlineCursorStep(ins) {
			return 0, false
		}

		switch ins.op.Instruction.Name {
		case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
			if ins.op.Addressing == cpu6502.ImmediateAddressing {
				break
			}
			address, known := ins.address(regs)
			if !known {
				return 0, false
			}
			if address >= prgStartAddress {
				return ex.views.Mapping(state).Physical(address)
			}
		}

		if ins.op.Addressing != cpu6502.RelativeAddressing {
			regs = ins.apply(ex.mem, state, regs)
		}

		pc += uint16(ins.size)
	}

	return 0, false
}

// inlineCursorStep reports whether the cursor scan can apply the instruction.
func inlineCursorStep(ins flowInstruction) bool {
	name := ins.op.Instruction.Name
	if ins.op.Instruction.Unofficial || name == cpu6502.JsrName ||
		cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(name) {

		return false
	}

	switch name {
	case cpu6502.PhaName, cpu6502.PhpName, cpu6502.PlaName, cpu6502.PlpName, cpu6502.TsxName, cpu6502.TxsName:
		return false
	default:
		return true
	}
}

// isCounterSource reports whether counterLoopPath can read the counter of
// the instruction.
func isCounterSource(ins flowInstruction) bool {
	switch ins.op.Instruction.Name {
	case cpu6502.InxName, cpu6502.DexName, cpu6502.InyName, cpu6502.DeyName,
		cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
		return true
	default:
		return false
	}
}

func counterMatchesCompare(step, compare flowInstruction) bool {
	if step.size != 1 {
		return false
	}
	switch compare.op.Instruction.Name {
	case cpu6502.CpxName:
		return step.op.Instruction.Name == cpu6502.InxName || step.op.Instruction.Name == cpu6502.DexName
	case cpu6502.CpyName:
		return step.op.Instruction.Name == cpu6502.InyName || step.op.Instruction.Name == cpu6502.DeyName
	default:
		return false
	}
}

func counterCompareLoad(compare string) string {
	switch compare {
	case cpu6502.CmpName:
		return cpu6502.LdaName
	case cpu6502.CpxName:
		return cpu6502.LdxName
	case cpu6502.CpyName:
		return cpu6502.LdyName
	default:
		return ""
	}
}
