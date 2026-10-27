package m6502

import "github.com/retroenv/retrodisasm/internal/mapper"

// followRAMJump follows a complete RAM prefix that ends with an absolute
// jump into PRG ROM. The prefix can select a bank before the final jump.
// A prefix with branches or calls uses the RAM control-flow analysis.
func (ex *mappingExplorer) followRAMJump(loc flowLocation, target uint16, regs registers) bool {
	if target >= prgStartAddress || ex.mem.IsRegister(target) {
		return false
	}
	if _, access := ex.mem.RAM(loc.state, target); access != mapper.RAMRead|mapper.RAMWrite {
		return false
	}
	if ex.mem.HasLatchReads() {
		ex.startRAMFlow(loc, target, regs)
		return true
	}
	program := ex.readRAMTransferProgram(loc, target, regs.ram, regs)
	if program.status != ramInterruptComplete {
		if program.status != ramInterruptWaiting {
			ex.startRAMFlow(loc, target, regs)
		}

		return true
	}
	loc.speculative = ex.speculativeCode(loc)
	loc.state = program.state
	if ex.allowedTransferTarget(loc.state, program.target.address, loc.speculative) {
		ex.markFlow(loc, program.target.address, mapper.EntryLocation)
		ex.jump(loc, program.target.address, program.regs)
	}

	return true
}

func (ex *mappingExplorer) requireRAMTransferInputs(loc flowLocation, ins flowInstruction, regs registers) bool {
	inputs := ins.indirectInputs(ex.mem, loc.state, regs)
	inputs.add(ins.mapperIndexSource(ex.mem, regs))
	address, value, known := ins.mapperStore(ex.mem, loc.state, regs)
	if known && ex.mem.IsRegister(address) {
		inputs.add(value.from)
	}

	return ex.requireValueInputs(loc, inputs)
}
