package m6502

// ramControlInputs requests values before RAM instructions consume references.
func (ex *mappingExplorer) ramControlInputs(work ramWork, ins flowInstruction) bool {
	loc := work.location.source
	regs := work.registers
	inputs := ins.ramScalarInputs(regs)
	inputs.ram = inputs.ram.union(ins.ramInputs(ex.mem, loc.state, regs))
	index, _ := ins.indexedSourceRegister(regs)
	inputs.add(index.from)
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

// ramScalarInputs requests the register and carry values that an operation reads.
func (ins flowInstruction) ramScalarInputs(regs registers) valueInputs {
	left, _, usesCarry := ins.scalarRAMUse(regs)
	var inputs valueInputs
	inputs.add(left.from)
	if usesCarry {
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
