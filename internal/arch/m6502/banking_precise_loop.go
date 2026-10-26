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

	path := paths.base + branchPath(paths.indexKey(fullyKnown(value)))*2

	return ex.localLoopPath(path, origin.context)
}

func (ex *mappingExplorer) localLoopPath(path branchPath, context int) branchPath {
	if ex.localLoopPaths == nil {
		ex.localLoopPaths = make(map[branchPath]int)
	}

	ex.localLoopPaths[path] = context

	return path
}

// counterLoopPath keeps known indexes separate when a loop writes indexed RAM.
// Calls in the loop can preserve an index that the direct copy check cannot use.
func (ex *mappingExplorer) counterLoopPath(loc, next flowLocation, regs registers) branchPath {
	if next.pc >= loc.pc {
		return next.path
	}
	step, ok := readFlowInstruction(ex.mem, loc.state, loc.pc-1)
	if !ok || step.size != 1 {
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

	if !value.known() || !ex.indexedRAMLoop(loc, next.pc, register) {
		return next.path
	}

	return ex.cursorLoopPath(loc, int(value.value), register, next.path)
}

func (ex *mappingExplorer) indexedRAMLoop(loc flowLocation, pc uint16, register valueSource) bool {
	for count := 0; count < plausibleInstructions && pc < loc.pc; count++ {
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok {
			return false
		}
		indexed := false
		switch ins.op.Addressing {
		case cpu6502.ZeroPageXAddressing, cpu6502.AbsoluteXAddressing:
			indexed = register == entryX
		case cpu6502.ZeroPageYAddressing, cpu6502.AbsoluteYAddressing:
			indexed = register == entryY
		}

		if indexed && ins.writesRAM() {
			_, access := ex.mem.RAM(loc.state, ins.operand)
			if access&mapper.RAMWrite != 0 {
				return true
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
