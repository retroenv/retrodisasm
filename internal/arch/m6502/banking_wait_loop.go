package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// stackSaveScan is the number of instructions after a TSX that can store the
// stack pointer.
const stackSaveScan = 4

// followWaitLoop continues at the callers of a function that waits in a jump
// to itself. Only an interrupt can end this loop. The function must save the
// stack pointer in RAM, directly or in a function that it called. The
// interrupt handler can then restore the stack pointer and continue in the
// function, which returns to its caller. The analysis does not follow this
// path. The CPU registers are unknown after it. RAM and the stack keep their
// values, as at other interrupts.
func (ex *mappingExplorer) followWaitLoop(loc flowLocation, regs registers) {
	if loc.context == rootContext || !ex.summaries[loc.context].savesStack {
		return
	}

	ex.ret(loc, registers{
		ram:   regs.ram,
		stack: regs.stack,
	})
}

// markStackSave records a TSX that a store of X to RAM follows. Only INX and
// DEX can change X before the store.
func (ex *mappingExplorer) markStackSave(loc flowLocation, pc uint16) {
	if loc.context == rootContext {
		return
	}
	for range stackSaveScan {
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok {
			return
		}
		switch ins.op.Instruction.Name {
		case cpu6502.InxName, cpu6502.DexName:
			pc += uint16(ins.size)
			continue

		case cpu6502.StxName:
			if _, access := ex.mem.RAM(loc.state, ins.operand); access&mapper.RAMWrite != 0 {
				ex.summaries[loc.context].savesStack = true
			}
		}

		return
	}
}

// returnStackSave gives the stack pointer save of a function to its caller.
func (ex *mappingExplorer) returnStackSave(summary *callSummary, site returnSite) {
	if summary.savesStack && site.context != rootContext {
		ex.summaries[site.context].savesStack = true
	}
}
