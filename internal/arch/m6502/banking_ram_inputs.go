package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// currentInputs excludes analyses that a new input set has replaced.
func (ex *mappingExplorer) currentInputs(context int) bool {
	if context == rootContext {
		return true
	}
	return !ex.summaries[context].obsolete
}

// invalidateInputs marks all existing analyses when a function needs more inputs.
func (ex *mappingExplorer) invalidateInputs(entry uint16) {
	for _, id := range ex.functions[entry] {
		ex.summaries[id].obsolete = true
	}
}

func (ex *mappingExplorer) requireInputs(work flowWork, ins flowInstruction) bool {
	loc := work.location
	regs := work.registers
	needs := ins.indirectInputs(ex.mem, loc.state, regs)
	needs.add(ins.mapperIndexSource(ex.mem, regs))
	needs.add(ins.indexedReadSource(ex.mem, loc.state, regs))
	needs.cpu |= mapperDependency(ex.stackBankInputs(work, ins))
	needs.cpu |= ex.returnStackInputs(work, ins)
	needs.add(ex.helperValueSource(work, ins))
	if ex.requireValueInputs(loc, needs) {
		return true
	}
	if work.location.context != rootContext {
		if needs := ex.functionRAMInputs(work.location, ins, work.registers); needs != (ramInputs{}) {
			ex.dependRAM(work.location.context, needs)
			return true
		}
	}

	return false
}

// stackBankInputs keeps literal stack saves from different code banks in
// separate analyses. A restored bank must return to its own caller bank.
func (ex *mappingExplorer) stackBankInputs(work flowWork, ins flowInstruction) uint8 {
	loc := work.location
	if loc.context == rootContext || ins.op.Instruction.Name != cpu6502.PhaName || !work.registers.a.known() {
		return 0
	}
	if loc.pc < prgStartAddress+2 {
		return 0
	}
	load, ok := readFlowInstruction(ex.mem, loc.state, loc.pc-2)
	if !ok || load.op.Instruction.Name != cpu6502.LdaName || load.op.Addressing != cpu6502.ImmediateAddressing ||
		byte(load.operand) != work.registers.a.value {

		return 0
	}
	entry := ex.summaries[loc.context].entry

	return ex.mem.BoundReadRegisters(loc.state, loc.pc-1) &^ uint8(ex.needs[entry])
}

// functionRAMInputs requests indirect addresses and the reads of short RAM
// helpers. General RAM reads create too many variants of large functions.
// A nested helper can still request an input through any caller.
func (ex *mappingExplorer) functionRAMInputs(loc flowLocation, ins flowInstruction, regs registers) ramInputs {
	needs := ins.ramInputs(ex.mem, loc.state, regs)
	if needs == (ramInputs{}) {
		return needs
	}
	switch ins.op.Addressing {
	case cpu6502.IndirectAddressing, cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
		return needs
	}

	if ex.ramInputHelper(loc) != 0 {
		return needs
	}
	return ramInputs{}
}

func (ex *mappingExplorer) ramInputHelper(loc flowLocation) ramHelperKind {
	entry := callEntry{
		state: loc.state,
		pc:    ex.summaries[loc.context].entry,
	}
	return ex.ramHelper(entry)
}

func (ex *mappingExplorer) ramHelper(entry callEntry) ramHelperKind {
	helper, checked := ex.ramHelpers[entry]
	if !checked {
		helper = ex.ramInputKind(entry)
		ex.ramHelpers[entry] = helper
	}

	return helper
}

// ramInputKind checks short mapper stores and RAM word arithmetic.
// Calls and backward branches stop the check. Forward targets must precede its return.
func (ex *mappingExplorer) ramInputKind(entry callEntry) ramHelperKind {
	var evidence helperStoreEvidence
	lastTarget := entry.pc
	branched := false
	for range 32 {
		ins, ok := readFlowInstruction(ex.mem, entry.state, entry.pc)
		if !ok || ins.op.Instruction.Unofficial {
			return 0
		}
		switch ins.op.Instruction.Name {
		case cpu6502.RtsName, cpu6502.JmpName:
			if entry.pc < lastTarget {
				return 0
			}
			return evidence.kind(branched)

		case cpu6502.JsrName, cpu6502.BrkName, cpu6502.RtiName:
			return 0
		}

		if ins.op.Addressing == cpu6502.RelativeAddressing {
			branched = true
			next := entry.pc + uint16(ins.size)
			target := next + uint16(int16(int8(ins.operand)))
			if target < next {
				return 0
			}
			lastTarget = max(lastTarget, target)
		}

		evidence.observe(ex.mem, entry.state, ins)

		entry.pc += uint16(ins.size)
	}

	return 0
}

// helperValueSource identifies a value that RAM word arithmetic would otherwise lose.
func (ex *mappingExplorer) helperValueSource(work flowWork, ins flowInstruction) valueSource {
	if work.location.context == rootContext || ex.ramInputHelper(work.location)&wordInputHelper == 0 {
		return 0
	}
	var value knownByte
	switch ins.op.Instruction.Name {
	case cpu6502.AdcName, cpu6502.SbcName, cpu6502.AndName, cpu6502.OraName, cpu6502.EorName:
		value = work.registers.a

	case cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName:
		if ins.op.Addressing != cpu6502.AccumulatorAddressing {
			return 0
		}
		value = work.registers.a

	case cpu6502.InxName, cpu6502.DexName:
		value = work.registers.x

	case cpu6502.InyName, cpu6502.DeyName:
		value = work.registers.y
	}

	return value.from
}

// callRegisters supplies only the inputs that the function has requested.
// An input that refers to a caller's entry register first needs that register.
func (ex *mappingExplorer) callRegisters(target uint16, site returnSite) (registers, bool) {
	needs := ex.needs[target]
	regs, missing := inheritRegisters(site.registers, needs)
	inputs := valueInputs{cpu: missing | mapperDependency(site.state.Inherited()&uint8(needs))}
	for i, value := range []knownByte{regs.a, regs.x, regs.y} {
		if needs&cpuDependency(entryA+valueSource(i)) != 0 {
			inputs.add(value.from)
		}
	}

	if site.tail {
		regs.stack = site.registers.stack
		inputs.cpu |= ex.tailReturnInputs(site, needs)
		for _, value := range regs.stack.values[:regs.stack.depth] {
			inputs.add(value.from)
		}
	}

	ram := ex.ramNeeds[target]
	for address := range ram.addresses() {
		if site.context != rootContext && site.registers.ram.missing(address) {
			inputs.ram.add(address)
		}

		value := site.registers.ram.read(address)
		inputs.add(value.from)
	}

	ready := !ex.requireValueInputs(flowLocation{context: site.context}, inputs)
	regs.ram.written = ramInputs{}
	regs.ram.values = site.registers.ram.values.selectInputs(ram)
	regs.ram.supplied = ram
	regs.ram.sources = true

	return regs, ready
}

func (ex *mappingExplorer) dependRAM(context int, needs ramInputs) {
	entry := ex.summaries[context].entry
	previous := ex.ramNeeds[entry]
	needs = needs.union(previous)
	if needs == previous {
		return
	}
	ex.ramNeeds[entry] = needs
	ex.invalidateInputs(entry)
	for _, site := range ex.functionCallers(entry) {
		ex.callFrom(entry, site)
	}
}

// widenRAMInputs bounds the function variants caused by RAM values. After
// two different inputs, another input uses unknown values. The supplied bits
// prevent that unknown input from requesting the same bytes again.
// An all-unknown input is the fallback and does not use a slot.
func (ex *mappingExplorer) widenRAMInputs(key callKey) callKey {
	// Short word helpers need each pointer value to compute its result.
	// Their code has no calls or backward branches.
	if !key.entry.speculative && ex.ramHelper(key.entry)&wordInputHelper != 0 {
		return key
	}
	if _, exists := ex.contexts[key]; exists {
		return key
	}
	base := key
	base.registers.ram.values = ramValues{}
	if key == base {
		return key
	}
	if ex.ramVariants[base] >= widenLimit {
		return base
	}
	ex.ramVariants[base]++

	return key
}

// ramInputs requests bytes that have not been written or supplied. Indirect
// operands also read their pointer bytes, including for store instructions.
func (ins flowInstruction) ramInputs(mem *mapper.Mapper, state mapper.Snapshot, regs registers) ramInputs {
	var needs ramInputs
	request := func(address uint16) {
		if offset, access := memoryRAM(mem, state, address); access != 0 && regs.ram.missing(offset) {
			needs.add(offset)
		}
	}
	switch ins.op.Addressing {
	case cpu6502.IndirectAddressing:
		request(ins.operand)
		request(ins.operand&0xff00 | uint16(byte(ins.operand+1)))
		return needs

	case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
		pointer := byte(ins.operand)
		if ins.op.Addressing == cpu6502.IndirectXAddressing {
			if !regs.x.known() {
				return needs
			}
			pointer += regs.x.value
		}

		request(uint16(pointer))
		request(uint16(pointer + 1))
	}

	if ins.op.Instruction.Name != cpu6502.JmpName &&
		(ins.op.ReadsMemory(cpu6502.MemoryReadInstructions) ||
			ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions)) {

		if address, known := ins.address(regs); known {
			request(address)
		}
	}

	return needs
}
