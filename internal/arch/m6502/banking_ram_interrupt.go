package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type ramInterruptTarget struct {
	entry   uint16
	address uint16

	prefix [ramInterruptCodeSize]byte
	size   uint8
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
	address, mapped := ex.readVector(entry.State, entry.Vector)
	if _, valid := ex.ramInterruptBytes(entry.State, address); !mapped || !valid {
		return
	}
	target := ramInterruptTarget{
		entry:   address,
		address: entry.Address,
	}
	if len(entry.InterruptPrefix)+ramJumpSize > ramInterruptCodeSize {
		return
	}
	copy(target.prefix[:], entry.InterruptPrefix)
	target.size = uint8(len(entry.InterruptPrefix))
	program := ex.replayRAMInterruptTarget(entry.State, target)
	if program.status != ramInterruptComplete {
		return
	}
	ex.rememberRAMInterruptProgram(target)
	if !slices.Contains(ex.ramInterrupts, target) {
		ex.ramInterrupts = append(ex.ramInterrupts, target)
	}

	ex.seedRAMInterrupt(entry.State, address)
}

func (ex *mappingExplorer) ramInterruptEntries() []mapper.RAMInterruptProgram {
	entries := slices.Clone(ex.ramPrograms)
	slices.SortFunc(entries, mapper.CompareRAMInterruptPrograms)
	return entries
}

func (ex *mappingExplorer) rememberRAMInterruptProgram(target ramInterruptTarget) {
	program := mapper.RAMInterruptProgram{
		Entry:  target.entry,
		Prefix: string(target.prefix[:target.size]),
	}
	if !slices.Contains(ex.ramPrograms, program) {
		ex.ramPrograms = append(ex.ramPrograms, program)
	}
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
		entry, mapped := ex.readVector(loc.state, vector)
		if !mapped {
			continue
		}
		if ex.observeInterruptPointers(loc, entry, written, after.ram) {
			return true
		}
		if !ex.ramInterruptCodeWrite(loc.state, entry, written) {
			continue
		}
		if ex.recordRAMInterrupt(loc, entry, after.ram) {
			return true
		}
	}

	return false
}

func (ex *mappingExplorer) ramInterruptBytes(state mapper.Snapshot, entry uint16) ([3]uint16, bool) {
	var bytes [3]uint16
	for i := range bytes {
		physical, valid := ex.readWriteRAM(state, entry+uint16(i))
		if !valid {
			return bytes, false
		}
		bytes[i] = physical
	}

	return bytes, true
}

// readWriteRAM returns the RAM offset of a CPU address that the CPU can read
// and write. A mapper register at the address makes the result invalid.
func (ex *mappingExplorer) readWriteRAM(state mapper.Snapshot, address uint16) (uint16, bool) {
	physical, access := memoryRAM(ex.mem, state, address)
	return physical, access == mapper.RAMRead|mapper.RAMWrite && !ex.mem.IsRegister(address)
}

// readVector reads a little-endian ROM word, such as an interrupt vector.
func (ex *mappingExplorer) readVector(state mapper.Snapshot, address uint16) (uint16, bool) {
	low, lowOK := ex.mem.ReadSnapshot(state, address)
	high, highOK := ex.mem.ReadSnapshot(state, address+1)

	return uint16(low) | uint16(high)<<8, lowOK && highOK
}

func (ex *mappingExplorer) recordRAMInterrupt(loc flowLocation, entry uint16, ram ramConstants) bool {
	program := ex.readRAMInterruptProgram(loc, entry, ram)
	if program.jump && (program.target.size != 0 || program.status == ramInterruptComplete) {
		ex.rememberRAMInterruptProgram(program.target)
	}

	if program.status == ramInterruptWaiting {
		return true
	}
	target := program.target
	if program.status == ramInterruptComplete {
		if !slices.Contains(ex.ramInterrupts, target) {
			ex.ramInterrupts = append(ex.ramInterrupts, target)
		}

		loc.state = program.state
		for _, pointer := range ex.interruptPointerCandidates(program.state, target.address) {
			if ex.recordInterruptPointer(loc, target.address, pointer, ram) {
				return true
			}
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
		program := ex.replayRAMInterruptTarget(state, target)
		if program.status != ramInterruptComplete || !ex.allowedTransferTarget(program.state, target.address, true) {
			continue
		}
		ex.seedInterruptPointer(program.state, target.address)
		loc := flowLocation{
			context:     rootContext,
			state:       program.state,
			pc:          target.address,
			speculative: true,
		}
		ex.markFlow(loc, target.address, mapper.EntryLocation)
		ex.enqueue(loc, program.regs)
	}
}
