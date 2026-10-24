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
	needs := ins.indirectCPUDepends(ex.mem, loc.state, regs) | ins.mapperIndexInputs(ex.mem, regs)
	needs |= mapperDependency(ex.stackBankInputs(work, ins))
	if needs != 0 {
		ex.depend(work.location.context, needs)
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

// functionRAMInputs requests indirect addresses and the reads of short bank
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

	entry := callEntry{
		state: loc.state,
		pc:    ex.summaries[loc.context].entry,
	}
	helper, checked := ex.ramHelpers[entry]
	if !checked {
		helper = codeProbe(ex.isRAMBankHelper(entry))
		ex.ramHelpers[entry] = helper
	}

	if helper {
		return needs
	}
	return ramInputs{}
}

// isRAMBankHelper checks a straight-line helper with a mapper store and a return or jump.
func (ex *mappingExplorer) isRAMBankHelper(entry callEntry) bool {
	store := false
	for range 32 {
		ins, ok := readFlowInstruction(ex.mem, entry.state, entry.pc)
		if !ok || ins.op.Instruction.Unofficial {
			return false
		}
		switch ins.op.Instruction.Name {
		case cpu6502.RtsName, cpu6502.JmpName:
			return store
		case cpu6502.JsrName, cpu6502.BrkName, cpu6502.RtiName:
			return false
		}

		if ins.op.Addressing == cpu6502.RelativeAddressing {
			return false
		}
		if ins.op.WritesMemory(cpu6502.MemoryWriteInstructions) && ins.operand >= prgStartAddress {
			_, handled := ex.mem.Write(entry.state, ins.operand, 0)
			store = store || handled
		}

		entry.pc += uint16(ins.size)
	}

	return false
}

// callRegisters supplies only the inputs that the function has requested.
// An input that refers to a caller's entry register first needs that register.
func (ex *mappingExplorer) callRegisters(target uint16, site returnSite) (registers, bool) {
	needs := ex.needs[target]
	regs, missing := inheritRegisters(site.registers, needs)
	missing |= mapperDependency(site.state.Inherited() & uint8(needs))
	if site.tail {
		regs.stack = site.registers.stack
		for _, value := range regs.stack.values[:regs.stack.depth] {
			if value.from != noEntry {
				missing |= cpuDependency(value.from)
			}
		}
	}

	var missingRAM ramInputs
	inputs := ex.ramNeeds[target]
	for address := range inputs.addresses() {
		if site.context != rootContext && site.registers.ram.missing(address) {
			missingRAM.add(address)
		}

		value := site.registers.ram.read(address)
		if value.from != noEntry {
			missing |= cpuDependency(value.from)
		}
	}

	if missing != 0 {
		ex.depend(site.context, missing)
	}

	if missingRAM != (ramInputs{}) {
		ex.dependRAM(site.context, missingRAM)
	}

	regs.ram.written = ramInputs{}
	regs.ram.values = site.registers.ram.values.selectInputs(inputs)
	regs.ram.supplied = inputs

	return regs, missing == 0 && missingRAM == (ramInputs{})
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
func (ex *mappingExplorer) widenRAMInputs(key callKey) callKey {
	if _, exists := ex.contexts[key]; exists {
		return key
	}
	base := key
	base.registers.ram.values = ramValues{}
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
