package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// splitDispatch describes the table loads and pointer stores before an
// indirect jump.
type splitDispatch struct {
	table       splitJumpTable
	interleaved bool
	indexStep   int8

	// start is the address of the first load. load is its opcode, and
	// lastHigh is set when the last store writes the pointer high byte.
	start    uint16
	load     byte
	lastHigh bool

	lowRAM  uint16
	highRAM uint16
}

type splitDispatchEntry struct {
	target uint16
	low    byte
	high   byte
}

// followSplitDispatch keeps local RAM and stack values through an indexed
// dispatch. The two load/store pairs must have run in this call context.
// An index that can exceed the table makes the inferred paths speculative.
func (ex *mappingExplorer) followSplitDispatch(loc, next flowLocation, regs registers, jump flowInstruction) {
	if jump.op.Addressing != cpu6502.IndirectAddressing {
		return
	}
	table, found := ex.splitDispatchSource(loc, jump.operand)
	if !found || !table.storesWritten(regs) {
		return
	}
	if table.interleaved && loc.speculative {
		return
	}
	index := ex.splitDispatchIndex(loc, table, regs)

	if ex.requireValueInput(loc, index.from) {
		return
	}
	for _, state := range ex.splitDispatchStates(loc, table) {
		if ex.limited {
			return
		}
		branch := loc
		branch.state = state
		branch.speculative = loc.speculative || state != loc.state
		next.state = state
		ex.followSplitBank(branch, next, regs, jump, table, index, state != loc.state)
	}
}

func (ex *mappingExplorer) splitDispatchSource(loc flowLocation, pointer uint16) (splitDispatch, bool) {
	lowRAM, highRAM, writable := indirectRAMPointer(ex.mem, loc.state, pointer)
	if !writable || lowRAM == highRAM || ex.mem.IsRegister(pointer) || ex.mem.IsRegister(samePageNext(pointer)) {
		return splitDispatch{}, false
	}
	for size := 10; size <= 13 && int(loc.pc) >= prgStartAddress+size; size++ {
		code, valid := ex.splitDispatchCode(loc, loc.pc-uint16(size))
		if !valid {
			continue
		}
		table, valid := splitDispatchTable(code, pointer)
		if !valid || min(table.table.low, table.table.high) < prgStartAddress {
			continue
		}
		_, destination, _, _ := tableByteSource(code)

		table.start = loc.pc - uint16(size)
		table.load = code[0]
		table.lastHigh = destination == pointer
		table.lowRAM = lowRAM
		table.highRAM = highRAM

		return table, true
	}

	return splitDispatch{}, false
}

func (ex *mappingExplorer) splitDispatchCode(loc flowLocation, start uint16) ([]byte, bool) {
	var code []byte
	for address := start; address < loc.pc; {
		if !ex.hasSplitDispatchInstruction(loc, address) {
			return nil, false
		}
		ins, valid := readFlowInstruction(ex.mem, loc.state, address)
		if !valid || address+uint16(ins.size) > loc.pc {
			return nil, false
		}
		for i := range uint16(ins.size) {
			value, _ := ex.mem.ReadSnapshot(loc.state, address+i)
			code = append(code, value)
		}

		address += uint16(ins.size)
	}

	return code, true
}

func (ex *mappingExplorer) hasSplitDispatchInstruction(loc flowLocation, address uint16) bool {
	for range ex.seenVariants(loc, address) {
		return true
	}

	return false
}

func (ex *mappingExplorer) splitDispatchEntries(state mapper.Snapshot, table splitJumpTable) []splitDispatchEntry {
	var entries []splitDispatchEntry
	for i := range table.count {
		entry, valid := ex.readSplitDispatchEntry(state, table.low+i, table.high+i)
		if !valid || table.contains(entry.target) {
			break
		}
		entries = append(entries, entry)
	}

	return entries
}

// readSplitDispatchEntry reads one table entry. The target must be
// executable.
func (ex *mappingExplorer) readSplitDispatchEntry(state mapper.Snapshot, low, high uint16) (splitDispatchEntry, bool) {
	lowByte, lowOK := ex.mem.ReadSnapshot(state, low)
	highByte, highOK := ex.mem.ReadSnapshot(state, high)
	entry := splitDispatchEntry{
		target: uint16(lowByte) | uint16(highByte)<<8,
		low:    lowByte,
		high:   highByte,
	}

	return entry, lowOK && highOK && ex.isExecutable(entry.target)
}

// storesWritten reports whether this call context wrote both pointer bytes.
func (table splitDispatch) storesWritten(regs registers) bool {
	return regs.ram.written.contains(table.lowRAM) && regs.ram.written.contains(table.highRAM)
}

func (table splitDispatch) registers(regs registers, index byte, entry splitDispatchEntry) registers {
	regs.ram.write(table.lowRAM, fullyKnown(entry.low))
	regs.ram.write(table.highRAM, fullyKnown(entry.high))
	if table.indexStep > 0 {
		index++
	}

	if loadIndexesY(table.load) {
		regs.y = fullyKnown(index)
	} else {
		regs.x = fullyKnown(index)
	}

	value := fullyKnown(entry.low)
	if table.lastHigh {
		value = fullyKnown(entry.high)
	}

	switch table.load {
	case opcodeLdaAbsoluteX, opcodeLdaAbsoluteY:
		regs.a = value
	case opcodeLdxAbsoluteY:
		regs.x = value
	case opcodeLdyAbsoluteX:
		regs.y = value
	}

	regs.nz = value

	return regs
}

func splitDispatchIndexBounded(index knownByte, count int) bool {
	for value := range 256 {
		if byte(value)&index.mask == index.value && value >= count {
			return false
		}
	}

	return true
}
