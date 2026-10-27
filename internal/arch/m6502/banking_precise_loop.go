package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type loopCursor struct {
	origin   loopOrigin
	position int
	register valueSource
}

// inlineLoopPath keeps known ROM read positions separate in a return-address
// reader. Repeated positions merge. The normal exploration budget still applies.
func (ex *mappingExplorer) inlineLoopPath(loc, next flowLocation, regs registers) branchPath {
	if next.pc > loc.pc || !ex.consumedReturnAddress(loc, regs) {
		return next.path
	}
	cursor, known := ex.inlineROMCursor(loc.state, next.pc, regs)
	if !known {
		return next.path
	}

	return ex.cursorLoopPath(loc, cursor, noEntry, next.path)
}

func (ex *mappingExplorer) cursorLoopPath(loc flowLocation, position int, register valueSource,
	fallback branchPath) branchPath {

	physical, mapped := ex.views.Mapping(loc.state).Physical(loc.pc)
	if !mapped {
		return fallback
	}
	key := loopCursor{
		origin: loopOrigin{
			context:     loc.context,
			physical:    physical,
			pc:          loc.pc,
			speculative: loc.speculative,
		},
		position: position,
		register: register,
	}
	if register != noEntry {
		return ex.counterIndexPath(key.origin, byte(position), fallback)
	}
	if path, exists := ex.loopCursorPaths[key]; exists {
		return path
	}
	base := ex.nextLoopPath + loopPathSpan
	if base < ex.nextLoopPath || base > ^branchPath(0)-(loopPathSpan-1) {
		return fallback
	}
	if ex.loopCursorPaths == nil {
		ex.loopCursorPaths = make(map[loopCursor]branchPath)
	}

	ex.nextLoopPath = base
	ex.loopCursorPaths[key] = base

	return ex.localLoopPath(base, loc.context)
}

func (ex *mappingExplorer) counterIndexPath(origin loopOrigin, value byte, fallback branchPath) branchPath {
	paths := ex.loopPaths[origin]
	if paths == nil {
		base := ex.nextLoopPath + loopPathSpan
		if base < ex.nextLoopPath || base > ^branchPath(0)-(loopPathSpan-1) {
			return fallback
		}
		if ex.loopPaths == nil {
			ex.loopPaths = make(map[loopOrigin]*loopPaths)
		}

		ex.nextLoopPath = base
		paths = &loopPaths{
			base: base,
		}
		ex.loopPaths[origin] = paths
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

// counterLoopPath keeps known counters separate for RAM writes at variable addresses.
// Calls in the loop can preserve an index that the direct copy check cannot use.
func (ex *mappingExplorer) counterLoopPath(loc, next flowLocation, regs registers) branchPath {
	if next.pc >= loc.pc {
		return next.path
	}
	step, ok := ex.counterLoopStep(loc)
	if !ok {
		return next.path
	}
	var value knownByte
	var register valueSource
	switch step.op.Instruction.Name {
	case cpu6502.InxName, cpu6502.DexName:
		value = regs.x
		register = entryX

	case cpu6502.InyName, cpu6502.DeyName:
		value = regs.y
		register = entryY

	default:
		return next.path
	}

	if !value.known() || !ex.counterRAMLoop(loc, next.pc) {
		return next.path
	}

	return ex.cursorLoopPath(loc, int(value.value), register, next.path)
}

func (ex *mappingExplorer) counterLoopStep(loc flowLocation) (flowInstruction, bool) {
	if loc.pc >= 3 {
		compare, known := readFlowInstruction(ex.mem, loc.state, loc.pc-2)
		if known && compare.op.Addressing == cpu6502.ImmediateAddressing {
			step, ok := readFlowInstruction(ex.mem, loc.state, loc.pc-3)
			if ok && counterMatchesCompare(step, compare) {
				return step, true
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

func (ex *mappingExplorer) inlineROMCursor(state mapper.Snapshot, pc uint16, regs registers) (int, bool) {
	for range 8 {
		ins, ok := readFlowInstruction(ex.mem, state, pc)
		if !ok || ins.op.Instruction.Unofficial {
			return 0, false
		}
		switch ins.op.Instruction.Name {
		case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
		default:
			return 0, false
		}

		if ins.op.Addressing != cpu6502.ImmediateAddressing {
			address, known := ins.address(regs)
			if !known || address < prgStartAddress {
				return 0, false
			}
			return ex.views.Mapping(state).Physical(address)
		}

		regs = ins.apply(ex.mem, state, regs)
		pc += uint16(ins.size)
	}

	return 0, false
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
