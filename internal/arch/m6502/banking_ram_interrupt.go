package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type ramInterruptTarget struct {
	entry   uint16
	address uint16
}

type interruptSeed struct {
	state   mapper.Snapshot
	targets int
}

// seedRAMInterruptHint keeps the vector of an inferred handler assignment.
// The parser supplies this hint only for a confirmed RAM JMP trampoline.
func (ex *mappingExplorer) seedRAMInterruptHint(entry mapper.Entry) {
	if entry.Vector != cpu6502.NMIAddress && entry.Vector != cpu6502.IrqAddress {
		return
	}
	low, lowOK := ex.mem.ReadSnapshot(entry.State, entry.Vector)
	high, highOK := ex.mem.ReadSnapshot(entry.State, entry.Vector+1)
	address := uint16(low) | uint16(high)<<8
	if _, valid := ex.ramInterruptBytes(entry.State, address); !lowOK || !highOK || !valid {
		return
	}
	target := ramInterruptTarget{
		entry:   address,
		address: entry.Address,
	}
	if !slices.Contains(ex.ramInterrupts, target) {
		ex.ramInterrupts = append(ex.ramInterrupts, target)
	}
}

func (ex *mappingExplorer) ramInterruptEntries() []uint16 {
	if len(ex.ramInterrupts) == 0 {
		return nil
	}
	entries := make([]uint16, len(ex.ramInterrupts))
	for i, target := range ex.ramInterrupts {
		entries[i] = target.entry
	}

	slices.Sort(entries)

	return slices.Compact(entries)
}

// observeRAMInterrupt records RAM targets used by interrupt handlers.
// All target bytes must be known on the same path.
func (ex *mappingExplorer) observeRAMInterrupt(work flowWork, ins flowInstruction, after registers) bool {
	loc := work.location
	if loc.speculative || !ins.writesRAM() || ins.op.Instruction.Unofficial {
		return false
	}
	address, known := ins.address(work.registers)
	written, access := memoryRAM(ex.mem, loc.state, address)
	if !known || access&mapper.RAMWrite == 0 || ex.mem.IsRegister(address) {
		return false
	}
	for _, vector := range interruptVectors {
		low, lowOK := ex.mem.ReadSnapshot(loc.state, vector)
		high, highOK := ex.mem.ReadSnapshot(loc.state, vector+1)
		if !lowOK || !highOK {
			continue
		}
		entry := uint16(low) | uint16(high)<<8
		if ex.observeInterruptPointers(loc, entry, written, after.ram) {
			return true
		}
		bytes, valid := ex.ramInterruptBytes(loc.state, entry)
		if !valid || !slices.Contains(bytes[:], written) {
			continue
		}
		if ex.recordRAMInterrupt(loc, entry, bytes, after.ram) {
			return true
		}
	}

	return false
}

func (ex *mappingExplorer) ramInterruptBytes(state mapper.Snapshot, entry uint16) ([3]uint16, bool) {
	var bytes [3]uint16
	for i := range bytes {
		address := entry + uint16(i)
		physical, access := memoryRAM(ex.mem, state, address)
		if access != mapper.RAMRead|mapper.RAMWrite || ex.mem.IsRegister(address) {
			return bytes, false
		}
		bytes[i] = physical
	}

	return bytes, true
}

func (ex *mappingExplorer) recordRAMInterrupt(loc flowLocation, entry uint16, bytes [3]uint16, ram ramConstants) bool {
	opcode := ram.read(bytes[0])
	if opcode.known() && opcode.value != 0x4c {
		return false
	}
	if ex.requireRAMInterruptInputs(loc, bytes[:], ram) {
		return true
	}
	low := ram.read(bytes[1])
	high := ram.read(bytes[2])
	target := ramInterruptTarget{
		entry:   entry,
		address: uint16(low.value) | uint16(high.value)<<8,
	}
	if opcode.known() && low.known() && high.known() && ex.isExecutable(target.address) {
		if !slices.Contains(ex.ramInterrupts, target) {
			ex.ramInterrupts = append(ex.ramInterrupts, target)
		}

		pointer := ex.interruptPointer(loc.state, target.address)
		if pointer.valid {
			return ex.observeInterruptPointer(loc, target.address, pointer.bytes[0], ram)
		}
	}

	return false
}

func (ex *mappingExplorer) requireRAMInterruptInputs(loc flowLocation, bytes []uint16, ram ramConstants) bool {
	if loc.context == rootContext {
		return false
	}
	var inputs valueInputs
	for _, address := range bytes {
		inputs.add(ram.read(address).from)
		if ram.missing(address) {
			inputs.ram.add(address)
		}
	}

	return ex.requireValueInputs(loc, inputs)
}

// seedRAMInterrupt follows each observed JMP target with fresh registers.
// The assignment and interrupt can occur in different program states.
func (ex *mappingExplorer) seedRAMInterrupt(state mapper.Snapshot, entry uint16) {
	ex.seedInterruptPointer(state, entry)
	if _, valid := ex.ramInterruptBytes(state, entry); !valid {
		return
	}
	for _, target := range ex.ramInterrupts {
		if target.entry != entry {
			continue
		}
		ex.seedInterruptPointer(state, target.address)
		loc := flowLocation{
			context:     rootContext,
			state:       state,
			pc:          target.address,
			speculative: true,
		}
		ex.markFlow(loc, target.address, mapper.EntryLocation)
		ex.enqueue(loc, registers{})
	}
}
