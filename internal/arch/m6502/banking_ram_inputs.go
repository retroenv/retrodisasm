package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type ramInputVariants struct {
	count  int
	joined ramValues
}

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
	return ex.requireValueInputs(work.location, ex.instructionInputs(work, ins))
}

func (ex *mappingExplorer) instructionInputs(work flowWork, ins flowInstruction) valueInputs {
	needs := ex.instructionValueInputs(work, ins)
	if work.location.context != rootContext {
		needs.ram = needs.ram.union(ex.functionRAMInputs(work.location, ins, work.registers))
	}

	return needs
}

func (ex *mappingExplorer) instructionValueInputs(work flowWork, ins flowInstruction) valueInputs {
	loc := work.location
	regs := work.registers
	needs := ins.indirectInputs(ex.mem, loc.state, regs)
	needs.add(ins.mapperIndexSource(ex.mem, regs))
	needs.add(ins.ramWriteIndexSource(ex.mem, loc.state, regs))
	needs.add(ins.indexedReadSource(ex.mem, loc.state, regs))
	needs.cpu |= mapperDependency(ex.stackBankInputs(work, ins))
	needs.cpu |= ex.returnStackInputs(work, ins)
	needs.add(ex.helperValueSource(work, ins))
	scalar := ins.scalarRAMInputs(ex.mem, loc.state, regs)
	needs.cpu |= scalar.cpu
	needs.ram = needs.ram.union(scalar.ram)

	return needs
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
	if ex.defersCopiedRAMInput(loc, ins, regs) {
		return ramInputs{}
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

// defersCopiedRAMInput keeps a copied byte as an entry reference.
// A later address or scalar use can request its value from the caller.
func (ex *mappingExplorer) defersCopiedRAMInput(loc flowLocation, ins flowInstruction, regs registers) bool {
	var store string
	switch ins.op.Instruction.Name {
	case cpu6502.LdaName:
		store = cpu6502.StaName
	case cpu6502.LdxName:
		store = cpu6502.StxName
	case cpu6502.LdyName:
		store = cpu6502.StyName
	default:
		return false
	}

	address, known := ins.address(regs)
	if !known || ex.mem.IsRegister(address) {
		return false
	}
	if _, access := ex.mem.RAM(loc.state, address); access&mapper.RAMRead == 0 {
		return false
	}
	next, valid := readFlowInstruction(ex.mem, loc.state, loc.pc+uint16(ins.size))
	if !valid || next.op.Instruction.Name != store {
		return false
	}
	after := ins.applyRegisters(regs, knownByte{})
	target, _, known := next.store(after)
	if !known || ex.mem.IsRegister(target) {
		return false
	}
	_, access := ex.mem.RAM(loc.state, target)

	return access&mapper.RAMWrite != 0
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
		// A helper that calls itself is no bank helper.
		ex.ramHelpers[entry] = 0
		helper = ex.ramInputKind(entry)
		ex.ramHelpers[entry] = helper
	}

	return helper
}

// ramInputKind checks short mapper stores, RAM word arithmetic, stack pointer
// saves, and jumps through RAM pointers. A call after a mapper store ends a
// far-call helper. A call to a short bank helper ends a helper that sets the
// bank from its CPU inputs. Other calls and backward branches stop the check.
// Forward targets must precede its return or call.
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
		case cpu6502.RtsName, cpu6502.JmpName, cpu6502.JsrName:
			if entry.pc < lastTarget {
				return 0
			}
			return ex.helperEndKind(entry, ins, evidence, branched)

		case cpu6502.BrkName, cpu6502.RtiName:
			return 0
		}

		if ins.op.Addressing == cpu6502.RelativeAddressing {
			branched = true
			next := entry.pc + uint16(ins.size)
			target := ins.branchTarget(next)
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

// helperEndKind returns the kind of a short helper at its return, jump, or
// call. A far-call helper selects the bank of a target and then calls a
// helper that jumps to the target. A helper can also calculate the bank from
// its CPU inputs and call a bank helper to select it. When the helper loads a
// register before the call, the loaded value usually selects the bank and
// not the CPU inputs.
func (ex *mappingExplorer) helperEndKind(entry callEntry, ins flowInstruction, evidence helperStoreEvidence,
	branched bool) ramHelperKind {

	state := entry.state
	if ins.op.Instruction.Name == cpu6502.JsrName {
		switch {
		case branched:
			return 0
		case evidence.bank:
			return bankInputHelper
		case evidence.load:
			return 0
		}

		callee := callEntry{
			state:       state,
			pc:          ins.operand,
			speculative: entry.speculative,
		}
		return ex.ramHelper(callee) & bankInputHelper
	}

	kind := evidence.kind(branched)
	if ins.op.Addressing == cpu6502.IndirectAddressing {
		if _, access := ex.mem.RAM(state, ins.operand); access&mapper.RAMRead != 0 {
			kind |= jumpInputHelper
		}
	}

	return kind
}

// helperValueSource identifies an input that bank or RAM word arithmetic can lose.
func (ex *mappingExplorer) helperValueSource(work flowWork, ins flowInstruction) valueSource {
	if work.location.context == rootContext || ex.ramInputHelper(work.location)&(bankInputHelper|wordInputHelper) == 0 {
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
func (ex *mappingExplorer) callRegisters(entry callEntry, site returnSite) (registers, bool) {
	needs := ex.needs[entry.pc]
	regs, missing := inheritRegisters(site.registers, needs)
	inputs := valueInputs{
		cpu: missing | mapperDependency(site.state.Inherited()&uint8(needs)),
	}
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

	ram := ex.ramNeeds[ex.functionRAMKey(entry.state, entry.pc)]
	for address := range ram.addresses() {
		if site.context != rootContext && site.registers.ram.missing(address) {
			inputs.ram.add(address)
		}

		value := site.registers.ram.read(address)
		inputs.add(value.from)
	}

	ready := !ex.requireValueInputs(flowLocation{
		context: site.context,
	}, inputs)
	regs.ram.written = ramInputs{}
	regs.ram.values = site.registers.ram.values.selectInputs(ram)
	regs.ram.supplied = ram
	regs.ram.sources = true

	return regs, ready
}

// functionRAMKey separates code at the same CPU address in different banks.
// An unknown entry bank keeps a shared fallback for that CPU address.
func (ex *mappingExplorer) functionRAMKey(state mapper.Snapshot, entry uint16) mapper.InstructionLocation {
	physical := -1
	if ex.mem != nil {
		if offset, mapped := ex.mem.Mapping(state).Physical(entry); mapped {
			physical = offset
		}
	}

	return mapper.InstructionLocation{
		ROMOffset: physical,
		Address:   entry,
	}
}

func (ex *mappingExplorer) invalidateRAMInputs(function mapper.InstructionLocation) {
	for _, id := range ex.functions[function.Address] {
		summary := ex.summaries[id]
		if ex.functionRAMKey(summary.entryState, summary.entry) == function {
			summary.obsolete = true
		}
	}
}

func (ex *mappingExplorer) dependRAM(context int, needs ramInputs) {
	summary := ex.summaries[context]
	entry := summary.entry
	function := ex.functionRAMKey(summary.entryState, entry)
	previous := ex.ramNeeds[function]
	needs = needs.union(previous)
	if needs == previous {
		return
	}

	ex.ramNeeds[function] = needs
	ex.invalidateRAMInputs(function)
	for _, site := range ex.functionCallers(entry) {
		state := ex.mem.Inherit(site.state, uint8(ex.needs[entry]))
		if ex.functionRAMKey(state, entry) != function {
			continue
		}
		ex.callFrom(entry, site)
	}
}

// widenRAMInputs keeps two exact RAM inputs for each function state. Later
// inputs keep only the bits that all nonempty inputs share. Supplied bits
// prevent repeated requests. An all-unknown input does not use a slot.
func (ex *mappingExplorer) widenRAMInputs(key callKey) callKey {
	if ex.preservesRAMRecord(key.entry.state, key.entry.pc) {
		return key
	}
	// Short word helpers need each pointer value to compute its result.
	// Short jump helpers need each pointer value to find their target.
	// Their code has no calls or backward branches.
	if !key.entry.speculative && ex.ramHelper(key.entry)&(wordInputHelper|jumpInputHelper) != 0 {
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
	variants := ex.ramVariants[base]
	if variants == nil {
		variants = &ramInputVariants{
			joined: key.registers.ram.values,
		}
		ex.ramVariants[base] = variants
	} else {
		variants.joined = variants.joined.join(key.registers.ram.values)
	}

	if variants.count >= widenLimit {
		key.registers.ram.values = variants.joined

		return key
	}

	variants.count++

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
		request(samePageNext(ins.operand))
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
