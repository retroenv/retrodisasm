package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

// ramControlInputs requests values before RAM instructions consume references.
func (ex *mappingExplorer) ramControlInputs(work ramWork, ins flowInstruction) bool {
	loc := work.location.source
	regs := work.registers
	inputs := ins.ramScalarInputs(regs)
	inputs.ram = inputs.ram.union(ins.ramInputs(ex.mem, loc.state, regs))
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.ZeroPageXAddressing:
		inputs.add(regs.x.from)
	case cpu6502.AbsoluteYAddressing, cpu6502.ZeroPageYAddressing:
		inputs.add(regs.y.from)
	}

	if ex.requireValueInputs(loc, inputs) || ex.requireRAMTransferInputs(loc, ins, regs) {
		return true
	}
	if needs := ex.readDepends(loc.state, ins, regs); needs != 0 {
		ex.requireMapperInputs(loc, needs)
		return true
	}

	return false
}

func (ex *mappingExplorer) ramControlReads(work ramWork, ins flowInstruction) ramWork {
	if !ex.mem.HasLatchReads() {
		return work
	}
	if address, _, known := ins.store(work.registers); known && ex.mem.IsRegister(address) {
		return work
	}
	reads := ins.latchReads(work.registers)
	for _, read := range reads.addresses[:reads.count] {
		state := work.location.source.state
		work.location.source.state, _ = ex.mem.ReadBankLatch(state, read.address, read.mask)
	}

	return work
}

func (ins flowInstruction) ramScalarInputs(regs registers) valueInputs {
	var inputs valueInputs
	switch ins.op.Instruction.Name {
	case cpu6502.AdcName, cpu6502.SbcName, cpu6502.AndName, cpu6502.OraName, cpu6502.EorName, cpu6502.CmpName:
		inputs.add(regs.a.from)

	case cpu6502.CpxName, cpu6502.InxName, cpu6502.DexName:
		inputs.add(regs.x.from)

	case cpu6502.CpyName, cpu6502.InyName, cpu6502.DeyName:
		inputs.add(regs.y.from)

	case cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			inputs.add(regs.a.from)
		}

	case cpu6502.BeqName, cpu6502.BneName, cpu6502.BplName, cpu6502.BmiName:
		inputs.add(regs.nz.from)
	}

	switch ins.op.Instruction.Name {
	case cpu6502.AdcName, cpu6502.SbcName, cpu6502.RolName, cpu6502.RorName, cpu6502.BccName, cpu6502.BcsName:
		inputs.add(regs.carry.from)
	}

	return inputs
}

func (ex *mappingExplorer) ramMapperWrite(work ramWork, ins flowInstruction) bool {
	loc := work.location
	address, value, known := ins.mapperStore(ex.mem, loc.source.state, work.registers)
	if !known || !ex.mem.IsRegister(address) {
		return false
	}
	if needs := ex.mem.WriteDepends(loc.source.state, address, value.value, value.mask); needs != 0 {
		ex.requireMapperInputs(loc.source, needs)
		return true
	}
	regs := ins.apply(ex.mem, loc.source.state, work.registers)
	loc.pc += uint16(ins.size)
	for _, state := range ex.writeStates(loc.source.state, address, value) {
		if loc.source.speculative {
			state = ex.mem.GuessModes(state)
			state = ex.mem.GuessRAMModes(state)
		}

		ex.observeModes(state)
		ex.observeRAMModes(state)
		loc.source.state = state
		ex.ramJump(ramWork{
			location:  loc,
			registers: regs,
		}, loc.pc)
	}

	return true
}
