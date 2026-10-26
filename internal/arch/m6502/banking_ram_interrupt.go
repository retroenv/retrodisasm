package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
)

type ramInterruptTarget struct {
	entry   uint16
	address uint16
}

type interruptSeed struct {
	state   mapper.Snapshot
	targets int
}

// observeRAMInterrupt records a complete absolute JMP at a RAM interrupt
// vector. The three bytes must be known on the same path.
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
		entry := uint16(low) | uint16(high)<<8
		bytes, valid := ex.ramInterruptBytes(loc.state, entry)
		if !lowOK || !highOK || !valid || !slices.Contains(bytes[:], written) {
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
	if ex.requireRAMInterruptInputs(loc, bytes, ram) {
		return true
	}
	low := ram.read(bytes[1])
	high := ram.read(bytes[2])
	target := ramInterruptTarget{
		entry:   entry,
		address: uint16(low.value) | uint16(high.value)<<8,
	}
	if opcode.known() && low.known() && high.known() && ex.isExecutable(target.address) &&
		!slices.Contains(ex.ramInterrupts, target) {

		ex.ramInterrupts = append(ex.ramInterrupts, target)
	}

	return false
}

func (ex *mappingExplorer) requireRAMInterruptInputs(loc flowLocation, bytes [3]uint16, ram ramConstants) bool {
	if loc.context == rootContext {
		return false
	}
	var cpu dependency
	var needs ramInputs
	for _, address := range bytes {
		value := ram.read(address)

		if value.from >= entryA && value.from <= entryY {
			cpu |= cpuDependency(value.from)
		}

		if ram.missing(address) {
			needs.add(address)
		}
	}

	if cpu != 0 {
		ex.depend(loc.context, cpu)
		return true
	}
	if needs != (ramInputs{}) {
		ex.dependRAM(loc.context, needs)
		return true
	}

	return false
}

// seedRAMInterrupt follows each observed JMP target with fresh registers.
// The assignment and interrupt can occur in different program states.
func (ex *mappingExplorer) seedRAMInterrupt(state mapper.Snapshot, entry uint16) {
	if _, valid := ex.ramInterruptBytes(state, entry); !valid {
		return
	}
	for _, target := range ex.ramInterrupts {
		if target.entry != entry {
			continue
		}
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
