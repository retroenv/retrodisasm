package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// continuationReturns are two return addresses for the check of a helper
// that continues after its call. The addition of one to the second address
// carries into the high byte.
var continuationReturns = [...]uint16{0xc010, 0xc0ff}

// continuesAfterCall reports whether a linear helper jumps to the address
// after its call. Such a helper pulls the return address, adds one, and jumps
// through the result. It can also pull more stack bytes, for example the
// return address of its caller. Then the bytes after the call are code and
// not an inline jump table.
func (ar *Arch6502) continuesAfterCall(start, jump uint16) bool {
	mem, ok := ar.mapper.(*mapper.Mapper)
	if !ok {
		return false
	}
	probe := mappingExplorer{
		mem: mem,
	}

	return probe.continuesAfterCall(mem.Snapshot(), start, jump)
}

// continuesAfterCall applies the linear code from start to the indirect JMP
// at jump. The result must be the address after the call for each of the
// two return addresses.
func (ex *mappingExplorer) continuesAfterCall(state mapper.Snapshot, start, jump uint16) bool {
	for _, ret := range continuationReturns {
		regs := registers{}
		regs.stack = regs.stack.push(fullyKnown(byte(ret >> 8))).push(fullyKnown(byte(ret)))
		for pc := start; pc != jump; {
			ins, ok := readFlowInstruction(ex.mem, state, pc)
			if !ok || pc > jump || int(jump-pc) < ins.size {
				return false
			}

			regs = ins.apply(ex.mem, state, regs)
			pc += uint16(ins.size)
		}

		ins, ok := readFlowInstruction(ex.mem, state, jump)
		if !ok || ins.op.Instruction.Name != cpu6502.JmpName || ins.op.Addressing != cpu6502.IndirectAddressing {
			return false
		}
		target, known := ins.jumpTarget(ex.mem, state, regs)
		if !known || target != ret+1 {
			return false
		}
	}

	return true
}
