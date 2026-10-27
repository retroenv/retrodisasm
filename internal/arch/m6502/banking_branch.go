package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// branchTarget returns the target of a relative branch. The offset is
// relative to the address of the next instruction.
func (ins flowInstruction) branchTarget(next uint16) uint16 {
	return next + uint16(int16(int8(ins.operand)))
}

// forwardLoopExit checks for a pointer copy after a forward loop exit.
// The copy needs the index from before the next loop iteration.
func (ex *mappingExplorer) forwardLoopExit(loc, next flowLocation, branch flowInstruction) bool {
	target := branch.branchTarget(next.pc)
	if target <= next.pc || target-next.pc > copyLoopMaxBytes || target/windowSize != loc.pc/windowSize {
		return false
	}
	if !ex.loopPointerExit(loc.state, target) {
		return false
	}
	for pc := next.pc; pc < target; {
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || ins.op.Instruction.Unofficial || leavesLinearCode(ins) {
			return false
		}
		nextPC := pc + uint16(ins.size)
		if ins.op.Addressing == cpu6502.RelativeAddressing {
			return ins.branchTarget(nextPC) <= loc.pc
		}
		pc = nextPC
	}

	return false
}

// loopPointerExit checks two indexed loads that store adjacent pointer bytes.
func (ex *mappingExplorer) loopPointerExit(state mapper.Snapshot, pc uint16) bool {
	low, ok := readFlowInstruction(ex.mem, state, pc)
	if !ok || !indexedPointerLoad(low) {
		return false
	}
	address, next, ok := ex.pointerStore(state, pc+uint16(low.size))
	if !ok {
		return false
	}
	high, ok := readFlowInstruction(ex.mem, state, next)
	if !ok {
		return false
	}
	if pointerIndexStep(low, high) {
		next += uint16(high.size)
		high, ok = readFlowInstruction(ex.mem, state, next)
	}

	if !ok || !indexedPointerLoad(high) || high.op.Addressing != low.op.Addressing {
		return false
	}
	other, _, ok := ex.pointerStore(state, next+uint16(high.size))
	wrapped := samePageNext(address)

	return ok && (other == address+1 || other == wrapped)
}

func (ex *mappingExplorer) pointerStore(state mapper.Snapshot, pc uint16) (uint16, uint16, bool) {
	ins, ok := readFlowInstruction(ex.mem, state, pc)
	if !ok || ins.op.Instruction.Name != cpu6502.StaName ||
		ins.op.Addressing != cpu6502.ZeroPageAddressing && ins.op.Addressing != cpu6502.AbsoluteAddressing {

		return 0, 0, false
	}
	address, access := ex.mem.RAM(state, ins.operand)

	return address, pc + uint16(ins.size), access&(mapper.RAMRead|mapper.RAMWrite) == mapper.RAMRead|mapper.RAMWrite
}

func indexedPointerLoad(ins flowInstruction) bool {
	if ins.op.Instruction.Name != cpu6502.LdaName {
		return false
	}
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing,
		cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
		return true
	default:
		return false
	}
}

func pointerIndexStep(load, step flowInstruction) bool {
	switch load.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.IndirectXAddressing:
		return step.op.Instruction.Name == cpu6502.InxName
	case cpu6502.AbsoluteYAddressing, cpu6502.IndirectYAddressing:
		return step.op.Instruction.Name == cpu6502.InyName
	default:
		return false
	}
}
