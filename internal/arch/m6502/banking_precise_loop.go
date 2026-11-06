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

	return ex.counterIndexPath(origin, value.value, next.path)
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
// loop iterations, so that each iteration keeps a known read index. Calls,
// jumps, returns, and stack operations end the scan.
func (ex *mappingExplorer) inlineROMCursor(state mapper.Snapshot, pc uint16, regs registers) (int, bool) {
	for range 8 {
		ins, ok := readFlowInstruction(ex.mem, state, pc)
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
