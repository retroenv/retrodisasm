package m6502

import (
	"iter"
	"math/bits"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ramInputs identifies the zero-page bytes that a function needs from its caller.
type ramInputs [4]uint64

// unknownRAMInputs supplies unknown values after the input set exceeds the
// constant cache. This bounds repeated analyses of large functions.
var unknownRAMInputs = ramInputs{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}

func (inputs ramInputs) addresses() iter.Seq[byte] {
	return func(yield func(byte) bool) {
		for word, mask := range inputs {
			for mask != 0 {
				bit := bits.TrailingZeros64(mask)
				if !yield(byte(word*64 + bit)) {
					return
				}
				mask &^= uint64(1) << bit
			}
		}
	}
}

func (ram *ramConstants) missing(address byte) bool {
	return (ram.written[address/64]|ram.supplied[address/64])&(uint64(1)<<(address%64)) == 0
}

// currentRAMInputs excludes analyses that a new input set has replaced.
func (ex *mappingExplorer) currentRAMInputs(context int) bool {
	if context == rootContext {
		return true
	}
	summary := ex.summaries[context]
	return summary.ramInputs == ex.ramNeeds[summary.entry]
}

func (ex *mappingExplorer) requireInputs(work flowWork, ins flowInstruction) bool {
	if needs := ins.indirectCPUDepends(work.registers) | ins.mapperIndexInputs(ex.mem, work.registers); needs != 0 {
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

// functionRAMInputs requests indirect addresses and the reads of short bank
// helpers. General RAM reads create too many variants of large functions.
// A nested helper can still request an input through any caller.
func (ex *mappingExplorer) functionRAMInputs(loc flowLocation, ins flowInstruction, regs registers) ramInputs {
	needs := ins.ramInputs(regs)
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
	var missingRAM ramInputs
	inputs := ex.ramNeeds[target]
	requested := inputs
	if requested == unknownRAMInputs {
		requested = ramInputs{}
	}
	for address := range requested.addresses() {
		if site.context != rootContext && site.registers.ram.missing(address) {
			missingRAM[address/64] |= uint64(1) << (address % 64)
		}
		value := site.registers.ram.read(address)
		if value.from != noEntry {
			missing |= cpuDependency(value.from)
		}
		regs.ram.write(address, value)
	}
	if missing != 0 {
		ex.depend(site.context, missing)
	}
	if missingRAM != (ramInputs{}) {
		ex.dependRAM(site.context, missingRAM)
	}
	regs.ram.written = [4]uint64{}
	regs.ram.supplied = inputs
	return regs, missing == 0 && missingRAM == (ramInputs{})
}

func (ex *mappingExplorer) dependRAM(context int, needs ramInputs) {
	entry := ex.summaries[context].entry
	previous := ex.ramNeeds[entry]
	count := 0
	for i := range needs {
		needs[i] |= previous[i]
		count += bits.OnesCount64(needs[i])
	}
	if count > len(ramConstants{}.values) {
		needs = unknownRAMInputs
	}
	if needs == previous {
		return
	}
	ex.ramNeeds[entry] = needs
	var sites []returnSite
	for _, id := range ex.functions[entry] {
		sites = append(sites, ex.summaries[id].callers...)
	}
	for _, site := range sites {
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
	base.registers.ram.values = [8]ramConstant{}
	if ex.ramVariants[base] >= widenLimit {
		return base
	}
	ex.ramVariants[base]++
	return key
}

// ramInputs requests bytes that have not been written or supplied. Indirect
// operands also read their pointer bytes, including for store instructions.
func (ins flowInstruction) ramInputs(regs registers) ramInputs {
	var needs ramInputs
	request := func(address uint16) {
		if address < 0x2000 && address&0x7ff < 0x100 && regs.ram.missing(byte(address)) {
			address &= 0xff
			needs[address/64] |= uint64(1) << (address % 64)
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
