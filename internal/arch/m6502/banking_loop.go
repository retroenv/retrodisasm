package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

const (
	copyLoopMaxBytes      = 32
	copyLoopMaxIterations = 16
)

// followCopyLoop finishes a short loop before the normal merge loses its
// index. The loop has one branch, a known exit, and only zero-page writes.
// All body instructions must have been reached in the same mapper state.
func (ex *mappingExplorer) followCopyLoop(loc, next flowLocation, regs registers, branch flowInstruction) bool {
	taken, known := branchTaken(branch.op.Instruction.Name, regs.nz, regs.carry)
	start := next.pc + uint16(int16(int8(branch.operand)))
	if !taken || !known || start >= loc.pc || loc.pc-start > copyLoopMaxBytes {
		return false
	}
	body := ex.copyLoopBody(loc, start)
	if len(body) == 0 {
		return false
	}
	for range copyLoopMaxIterations {
		for _, ins := range body {
			if !ex.copyLoopStep(loc, ins, regs) {
				return false
			}
			regs = ins.apply(ex.mem, loc.state, regs)
		}
		taken, known = branchTaken(branch.op.Instruction.Name, regs.nz, regs.carry)
		if !known {
			return false
		}
		if !taken {
			ex.enqueueFrom(loc, next, regs)
			return true
		}
	}
	return false
}

func (ex *mappingExplorer) copyLoopBody(loc flowLocation, start uint16) []flowInstruction {
	var body []flowInstruction
	for pc := start; pc < loc.pc; {
		at := loc
		at.pc, at.branch = pc, false
		_, sequential := ex.seen[at]
		at.branch = true
		_, branched := ex.seen[at]
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || !sequential && !branched || ins.op.Instruction.Unofficial ||
			pc+uint16(ins.size) > loc.pc || ins.op.Addressing == cpu6502.RelativeAddressing ||
			ins.op.Instruction.Name == cpu6502.JsrName ||
			cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) {

			return nil
		}
		body = append(body, ins)
		pc += uint16(ins.size)
	}
	return body
}

func (ex *mappingExplorer) copyLoopStep(loc flowLocation, ins flowInstruction, regs registers) bool {
	if ins.indirectCPUDepends(regs) != 0 || ex.readDepends(loc.state, ins, regs) != 0 {
		return false
	}
	if ins.op.Addressing == cpu6502.AccumulatorAddressing ||
		!ins.op.WritesMemory(cpu6502.MemoryWriteInstructions) &&
			!ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions) {

		return true
	}
	address, known := ins.address(regs)
	return known && address < 0x2000 && address&0x7ff < 0x100
}
