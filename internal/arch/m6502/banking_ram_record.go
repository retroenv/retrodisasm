package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type ramRecordAccess uint8

const (
	ramRecordRead ramRecordAccess = 1 << iota
	ramRecordWrite
	ramRecordBlocked

	ramRecordTransfer = ramRecordRead | ramRecordWrite
)

// preservesRAMRecord keeps the input combinations of a record decoder.
// A merged ROM cursor can lose the destination read from that record.
func (ex *mappingExplorer) preservesRAMRecord(state mapper.Snapshot, entry uint16) bool {
	return ex.ramRecords[ex.functionRAMKey(state, entry)] == ramRecordTransfer
}

// observeRAMRecord requires indirect ROM reads and RAM writes before a call
// or backward branch. Larger functions keep their normal input limits.
func (ex *mappingExplorer) observeRAMRecord(work flowWork, ins flowInstruction) {
	loc := work.location
	if loc.context == rootContext || ins.op.Instruction.Unofficial {
		return
	}
	entry := ex.summaries[loc.context]
	function := ex.functionRAMKey(entry.entryState, entry.entry)
	if ex.ramRecords[function] == ramRecordTransfer {
		return
	}
	access := ex.ramRecordContexts[loc.context]
	if access&ramRecordBlocked != 0 {
		return
	}
	if ins.endsRAMRecordPrefix(loc.pc) {
		ex.setRAMRecordAccess(loc.context, access|ramRecordBlocked)
		return
	}
	access |= ex.ramRecordAccess(work, ins)
	if access == 0 {
		return
	}
	ex.setRAMRecordAccess(loc.context, access)
	if access&ramRecordTransfer != ramRecordTransfer {
		return
	}
	if ex.ramRecords == nil {
		ex.ramRecords = make(map[mapper.InstructionLocation]ramRecordAccess)
	}

	ex.ramRecords[function] = ramRecordTransfer
}

func (ex *mappingExplorer) setRAMRecordAccess(context int, access ramRecordAccess) {
	if ex.ramRecordContexts == nil {
		ex.ramRecordContexts = make(map[int]ramRecordAccess)
	}

	ex.ramRecordContexts[context] = access
}

func (ex *mappingExplorer) ramRecordAccess(work flowWork, ins flowInstruction) ramRecordAccess {
	switch ins.op.Addressing {
	case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
	default:
		return 0
	}

	loc := work.location
	address, known := ins.address(work.registers)
	if !known {
		return 0
	}
	var access ramRecordAccess
	if ins.op.ReadsMemory(cpu6502.MemoryReadInstructions) && address >= prgStartAddress {
		if _, mapped := ex.views.Mapping(loc.state).Physical(address); mapped {
			access |= ramRecordRead
		}
	}

	if ins.writesRAM() {
		if _, mode := ex.mem.RAM(loc.state, address); mode&mapper.RAMWrite != 0 {
			access |= ramRecordWrite
		}
	}

	return access
}

func (ins flowInstruction) endsRAMRecordPrefix(pc uint16) bool {
	if ins.op.Instruction.Name == cpu6502.JsrName || ins.op.Instruction.Name == cpu6502.JmpName {
		return true
	}
	return ins.op.Addressing == cpu6502.RelativeAddressing && ins.branchTarget(pc+uint16(ins.size)) <= pc
}
