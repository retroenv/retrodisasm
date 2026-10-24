package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

// pollingLoopRegisters clears a RAM value that a loop repeatedly reads.
// An interrupt can change the byte. The loop must not keep its old value.
// The loop body must have no stores, calls, jumps, or returns.
func (ex *mappingExplorer) pollingLoopRegisters(loc flowLocation, start uint16, regs registers) registers {
	if start >= loc.pc {
		return regs
	}
	var last flowInstruction
	for pc := start; pc < loc.pc; {
		ins, ok := readFlowInstruction(ex.mem, loc.state, pc)
		if !ok || ins.op.Instruction.Unofficial || ins.writesRAM() || ins.op.Instruction.Name == cpu6502.JsrName ||
			cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) ||
			pc+uint16(ins.size) > loc.pc {

			return regs
		}
		last = ins
		pc += uint16(ins.size)
	}

	if address, ok := last.polledRAMAddress(); ok {
		if offset, access := ex.mem.RAM(loc.state, address); access != 0 {
			regs.ram.write(offset, knownByte{})
		}
	}

	return regs
}

func (ins flowInstruction) polledRAMAddress() (uint16, bool) {
	switch ins.op.Instruction.Name {
	case cpu6502.CmpName, cpu6502.CpxName, cpu6502.CpyName,
		cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName, cpu6502.BitName:
	default:
		return 0, false
	}

	switch ins.op.Addressing {
	case cpu6502.ZeroPageAddressing, cpu6502.AbsoluteAddressing:
	default:
		return 0, false
	}

	_, ok := ramAddress(ins.operand)

	return ins.operand, ok
}
