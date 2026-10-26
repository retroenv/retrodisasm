package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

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
	pointer := ex.interruptPointer(loc.state, entry)
	if !pointer.valid || !slices.Contains(pointer.bytes[:], written) {
		return false
	}
	if ex.requireRAMInterruptInputs(loc, pointer.bytes[:], ram) {
		return true
	}
	low := ram.read(pointer.bytes[0])
	high := ram.read(pointer.bytes[1])
	target := indirectInterruptTarget{
		entry:   entry,
		pointer: pointer.address,
		address: uint16(low.value) | uint16(high.value)<<8,
	}
	if low.known() && high.known() && ex.isExecutable(target.address) &&
		!slices.Contains(ex.indirectInterrupts, target) {

		ex.indirectInterrupts = append(ex.indirectInterrupts, target)
	}

	return false
}

func (ex *mappingExplorer) interruptPointer(state mapper.Snapshot, entry uint16) interruptPointer {
	key := callEntry{
		state: state,
		pc:    entry,
	}
	if pointer, checked := ex.interruptPointers[key]; checked {
		return pointer
	}
	if ex.interruptPointers == nil {
		ex.interruptPointers = make(map[callEntry]interruptPointer)
	}

	pointer := ex.findInterruptPointer(state, entry)
	ex.interruptPointers[key] = pointer

	return pointer
}

// findInterruptPointer checks a short handler prefix without branches or calls.
// Literal mapper writes take effect before the pointer read.
func (ex *mappingExplorer) findInterruptPointer(state mapper.Snapshot, pc uint16) interruptPointer {
	var regs registers
	for range 16 {
		ins, ok := readFlowInstruction(ex.mem, state, pc)
		if !ok || ins.op.Instruction.Unofficial || ins.op.Instruction.Name == cpu6502.KilName {
			return interruptPointer{}
		}
		if ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing == cpu6502.IndirectAddressing {
			return ex.interruptRAMPointer(state, ins.operand)
		}
		if ins.op.Addressing == cpu6502.RelativeAddressing || ins.op.Instruction.Name == cpu6502.JsrName ||
			cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) {

			return interruptPointer{}
		}
		after, valid := ex.interruptPrefixWrite(state, ins, regs)
		if !valid {
			return interruptPointer{}
		}
		regs = ins.apply(ex.mem, state, regs)
		state = after
		pc += uint16(ins.size)
	}

	return interruptPointer{}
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
	pointer := interruptPointer{address: address}
	high := address&0xff00 | uint16(byte(address+1))
	for i, at := range []uint16{address, high} {
		physical, access := memoryRAM(ex.mem, state, at)
		if access != mapper.RAMRead|mapper.RAMWrite || ex.mem.IsRegister(at) {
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
	base := ex.nextLoopPath + loopPathSpan
	if base < ex.nextLoopPath || base > ^branchPath(0)-(loopPathSpan-1) {
		return 0
	}
	if ex.interruptPaths == nil {
		ex.interruptPaths = make(map[indirectInterruptTarget]branchPath)
	}

	ex.nextLoopPath = base
	ex.interruptPaths[target] = base

	return base
}
