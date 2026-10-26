package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type splitDispatch struct {
	table       splitJumpTable
	start       uint16
	load        byte
	lastHigh    bool
	lowRAM      uint16
	highRAM     uint16
	interleaved bool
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
	if !found || !regs.ram.written.contains(table.lowRAM) || !regs.ram.written.contains(table.highRAM) {
		return
	}
	if table.interleaved && loc.speculative {
		return
	}
	index := regs.x
	if table.load == 0xb9 || table.load == 0xbe {
		index = regs.y
	}

	if index.from != noEntry {
		ex.depend(loc.context, cpuDependency(index.from))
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
	high := pointer&0xff00 | uint16(byte(pointer+1))
	lowRAM, lowAccess := memoryRAM(ex.mem, loc.state, pointer)
	highRAM, highAccess := memoryRAM(ex.mem, loc.state, high)
	if lowAccess != mapper.RAMRead|mapper.RAMWrite || highAccess != mapper.RAMRead|mapper.RAMWrite ||
		lowRAM == highRAM || ex.mem.IsRegister(pointer) || ex.mem.IsRegister(high) {

		return splitDispatch{}, false
	}
	for size := 10; size <= 12 && int(loc.pc) >= prgStartAddress+size; size++ {
		code, valid := ex.splitDispatchCode(loc, loc.pc-uint16(size))
		if !valid {
			continue
		}
		table, valid := splitDispatchTable(code, pointer)
		if !valid || min(table.table.low, table.table.high) < prgStartAddress {
			continue
		}
		_, _, second, _ := tableByteSource(code)
		_, destination, _, _ := tableByteSource(second)

		table.start = loc.pc - uint16(size)
		table.load = code[0]
		table.lastHigh = destination == high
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
	loc.pc = address
	for _, branch := range []bool{false, true} {
		loc.branch = branch
		for _, speculative := range []bool{false, true} {
			loc.speculative = speculative
			if _, found := ex.seen[loc]; found {
				return true
			}
		}
	}

	return false
}

func (ex *mappingExplorer) splitDispatchEntries(state mapper.Snapshot, table splitJumpTable) []splitDispatchEntry {
	var entries []splitDispatchEntry
	for i := range table.count {
		low, lowOK := ex.mem.ReadSnapshot(state, table.low+i)
		high, highOK := ex.mem.ReadSnapshot(state, table.high+i)
		target := uint16(low) | uint16(high)<<8
		if !lowOK || !highOK || !ex.isExecutable(target) || table.contains(target) {
			break
		}
		entries = append(entries, splitDispatchEntry{
			target: target,
			low:    low,
			high:   high,
		})
	}

	return entries
}

func (table splitDispatch) registers(regs registers, index byte, entry splitDispatchEntry) registers {
	regs.ram.write(table.lowRAM, fullyKnown(entry.low))
	regs.ram.write(table.highRAM, fullyKnown(entry.high))
	if table.load == 0xb9 || table.load == 0xbe {
		regs.y = fullyKnown(index)
	} else {
		regs.x = fullyKnown(index)
	}

	value := fullyKnown(entry.low)
	if table.lastHigh {
		value = fullyKnown(entry.high)
	}

	switch table.load {
	case 0xbd, 0xb9:
		regs.a = value
	case 0xbe:
		regs.x = value
	case 0xbc:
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
