package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const (
	copyLoopMaxBytes      = 32
	copyLoopMaxBodyBytes  = 128
	copyLoopMaxIterations = 256
)

// followCopyLoop finishes a short loop before the normal merge loses its
// index. The loop has one branch, a known exit, and only RAM writes.
// All body instructions must have been reached in the same mapper state.
func (ex *mappingExplorer) followCopyLoop(loc, next flowLocation, regs registers, branch flowInstruction) bool {
	taken, known := branchTaken(branch.op.Instruction.Name, regs.nz, regs.carry)
	start := branch.branchTarget(next.pc)
	if !taken || !known || start >= loc.pc || loc.pc-start > copyLoopMaxBodyBytes {
		return false
	}
	body := ex.copyLoopBody(loc, start)
	if len(body) == 0 {
		return false
	}

	return ex.finishCopyLoop(loc, next, regs, branch, body)
}

func (ex *mappingExplorer) finishCopyLoop(loc, next flowLocation, regs registers, branch flowInstruction,
	body []flowInstruction) bool {

	start := branch.branchTarget(next.pc)
	var inputs valueInputs
	for range copyLoopMaxIterations {
		at := loc
		at.pc = start
		for _, ins := range body {
			work := flowWork{
				location:  at,
				registers: regs,
			}
			// RAM bytes keep their entry references. Request values only when
			// an address or a scalar operation needs them.
			needs := ex.instructionValueInputs(work, ins)
			inputs.cpu |= needs.cpu
			inputs.ram = inputs.ram.union(needs.ram)
			if !ex.copyLoopStep(at, ins, regs) {
				return ex.requireValueInputs(loc, inputs)
			}

			after := ins.apply(ex.mem, loc.state, regs)
			if inputs == (valueInputs{}) && ex.observeRAMInterrupt(work, ins, after) {
				return true
			}
			regs = after
			at.pc += uint16(ins.size)
		}

		taken, known := branchTaken(branch.op.Instruction.Name, regs.nz, regs.carry)
		if !known {
			return ex.requireValueInputs(loc, inputs)
		}
		if !taken {
			if ex.requireValueInputs(loc, inputs) {
				return true
			}

			ex.enqueueFrom(loc, next, regs)
			return true
		}
	}

	return ex.requireValueInputs(loc, inputs)
}

func (ex *mappingExplorer) copyLoopBody(loc flowLocation, start uint16) []flowInstruction {
	var body []flowInstruction
	for pc := start; pc < loc.pc; {
		at := loc
		at.pc = pc
		at.branch = false
		_, sequential := ex.seen[at]
		at.branch = true
		_, branched := ex.seen[at]
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || !sequential && !branched || ins.op.Instruction.Unofficial ||
			pc+uint16(ins.size) > loc.pc || ins.op.Addressing == cpu6502.RelativeAddressing || leavesLinearCode(ins) {

			return nil
		}
		body = append(body, ins)
		pc += uint16(ins.size)
	}

	return body
}

func (ex *mappingExplorer) copyLoopStep(loc flowLocation, ins flowInstruction, regs registers) bool {
	if ins.indirectInputs(ex.mem, loc.state, regs) != (valueInputs{}) || ex.readDepends(loc.state, ins, regs) != 0 {
		return false
	}
	if !ins.writesRAM() {
		return true
	}
	address, known := ins.address(regs)
	if !known || ex.mem.IsRegister(address) {
		return false
	}
	_, access := ex.mem.RAM(loc.state, address)

	return access == mapper.RAMRead|mapper.RAMWrite
}

// leavesLinearCode reports whether an instruction calls a subroutine or does
// not continue at the next instruction. A loop body scan stops at it.
func leavesLinearCode(ins flowInstruction) bool {
	return ins.op.Instruction.Name == cpu6502.JsrName ||
		cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name)
}
