package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const interruptPointerInstructionLimit = 16

type interruptPointerWork struct {
	state     mapper.Snapshot
	pc        uint16
	registers registers
}

type interruptPointer struct {
	address uint16
	bytes   [2]uint16
	valid   bool
}

type indirectInterruptTarget struct {
	entry   uint16
	pointer uint16
	address uint16
}

func (ex *mappingExplorer) observeInterruptPointers(loc flowLocation, entry, written uint16, ram ramConstants) bool {
	if ex.observeInterruptPointer(loc, entry, written, ram) {
		return true
	}
	for _, target := range ex.ramInterrupts {
		if target.entry == entry && ex.observeInterruptPointer(loc, target.address, written, ram) {
			return true
		}
	}

	return false
}

// observeInterruptPointer records complete RAM pointers used by interrupt handlers.
// Each pointer value must have been written on one known path.
func (ex *mappingExplorer) observeInterruptPointer(loc flowLocation, entry, written uint16, ram ramConstants) bool {
	for _, pointer := range ex.interruptPointerCandidates(loc.state, entry) {
		if slices.Contains(pointer.bytes[:], written) && ex.recordInterruptPointer(loc, entry, pointer, ram) {
			return true
		}
	}

	return false
}

func (ex *mappingExplorer) recordInterruptPointer(loc flowLocation, entry uint16, pointer interruptPointer,
	ram ramConstants) bool {

	if ex.requireRAMInterruptInputs(loc, pointer.bytes[:], ram) {
		return true
	}
	address, known := knownWord(ram.read(pointer.bytes[0]), ram.read(pointer.bytes[1]))
	target := indirectInterruptTarget{
		entry:   entry,
		pointer: pointer.address,
		address: address,
	}
	if known && ex.isExecutable(target.address) && !slices.Contains(ex.indirectInterrupts, target) {
		ex.indirectInterrupts = append(ex.indirectInterrupts, target)
	}

	return false
}

func (ex *mappingExplorer) interruptPointerCandidates(state mapper.Snapshot, entry uint16) []interruptPointer {
	key := callEntry{
		state: state,
		pc:    entry,
	}
	if pointers, checked := ex.interruptPointers[key]; checked {
		return pointers
	}
	if ex.interruptPointers == nil {
		ex.interruptPointers = make(map[callEntry][]interruptPointer)
	}

	pointers := ex.findInterruptPointers(state, entry)
	ex.interruptPointers[key] = pointers

	return pointers
}

// findInterruptPointers follows short handler paths until an indirect jump.
// Calls can lead to a dispatcher. Return continuations are not scanned.
// All paths share the instruction limit. Literal mapper writes take effect.
func (ex *mappingExplorer) findInterruptPointers(state mapper.Snapshot, pc uint16) []interruptPointer {
	pending := []interruptPointerWork{
		{
			state: state,
			pc:    pc,
		},
	}
	var seen []interruptPointerWork
	var pointers []interruptPointer
	for range interruptPointerInstructionLimit {
		if len(pending) == 0 {
			break
		}
		work := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if slices.Contains(seen, work) {
			continue
		}
		seen = append(seen, work)
		ins, valid := readFlowInstruction(ex.mem, work.state, work.pc)
		if !valid || ins.op.Instruction.Unofficial || ins.op.Instruction.Name == cpu6502.KilName {
			continue
		}
		if ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing == cpu6502.IndirectAddressing {
			pointer := ex.interruptRAMPointer(work.state, ins.operand)
			if pointer.valid && !slices.Contains(pointers, pointer) {
				pointers = append(pointers, pointer)
			}

			continue
		}

		pending = ex.appendInterruptPointerWork(pending, work, ins)
	}

	return pointers
}

func (ex *mappingExplorer) appendInterruptPointerWork(pending []interruptPointerWork, work interruptPointerWork,
	ins flowInstruction) []interruptPointerWork {

	next := work
	next.pc += uint16(ins.size)
	if ins.op.Addressing == cpu6502.RelativeAddressing {
		branch := next
		branch.pc = ins.branchTarget(next.pc)

		return append(pending, branch, next)
	}
	if ins.op.Instruction.Name == cpu6502.JsrName {
		// Apply the RAM stack write before the helper reads memory.
		next.registers.ram = ins.applyRAM(ex.mem, work.state, work.registers)
		address := next.pc - 1
		next.registers.stack = next.registers.stack.push(fullyKnown(byte(address >> 8))).push(fullyKnown(byte(address)))
		next.pc = ins.operand

		return append(pending, next)
	}
	if ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing == cpu6502.AbsoluteAddressing {
		next.pc = ins.operand
		return append(pending, next)
	}
	if ins.endsLinearPrefix() {
		return pending
	}
	after, valid := ex.interruptPrefixWrite(work.state, ins, work.registers)
	if !valid {
		return pending
	}
	next.registers = ins.apply(ex.mem, work.state, work.registers)
	next.state = after

	return append(pending, next)
}

func (ex *mappingExplorer) interruptPrefixWrite(state mapper.Snapshot, ins flowInstruction,
	regs registers) (mapper.Snapshot, bool) {

	if !ins.writesRAM() {
		return state, true
	}
	address, value, known := ins.mapperStore(ex.mem, state, regs)
	if !known {
		return state, false
	}
	if !ex.mem.IsRegister(address) {
		return state, true
	}
	if !value.known() || ex.mem.WriteDepends(state, address, value.value, value.mask) != 0 {
		return state, false
	}

	return ex.mem.Write(state, address, value.value)
}

func (ex *mappingExplorer) interruptRAMPointer(state mapper.Snapshot, address uint16) interruptPointer {
	pointer := interruptPointer{
		address: address,
	}
	for i, at := range []uint16{address, samePageNext(address)} {
		physical, valid := ex.readWriteRAM(state, at)
		if !valid {
			return interruptPointer{}
		}
		pointer.bytes[i] = physical
	}

	pointer.valid = true

	return pointer
}

// seedInterruptPointer supplies only the observed pointer. The handler selects
// its banks. CPU registers and other RAM values can change before the interrupt.
func (ex *mappingExplorer) seedInterruptPointer(state mapper.Snapshot, entry uint16) {
	for _, target := range ex.indirectInterrupts {
		if target.entry != entry {
			continue
		}
		pointer := ex.interruptRAMPointer(state, target.pointer)
		if !pointer.valid {
			continue
		}
		var regs registers
		regs.ram.write(pointer.bytes[0], fullyKnown(byte(target.address)))
		regs.ram.write(pointer.bytes[1], fullyKnown(byte(target.address>>8)))
		loc := flowLocation{
			context:     rootContext,
			path:        ex.interruptPointerPath(target),
			state:       state,
			pc:          entry,
			speculative: true,
		}
		ex.markFlow(loc, entry, mapper.EntryLocation)
		ex.enqueue(loc, regs)
	}
}

// interruptPointerPath keeps observed pointer values on separate paths.
func (ex *mappingExplorer) interruptPointerPath(target indirectInterruptTarget) branchPath {
	if path, exists := ex.interruptPaths[target]; exists {
		return path
	}
	base, reserved := ex.allocateLoopPaths()
	if !reserved {
		return 0
	}
	if ex.interruptPaths == nil {
		ex.interruptPaths = make(map[indirectInterruptTarget]branchPath)
	}

	ex.interruptPaths[target] = base

	return base
}
