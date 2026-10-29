package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type dataPointerPage struct {
	context     int
	code        int
	pc          uint16
	lowBase     int
	highDelta   int
	speculative bool
}

// followTableDataPointers keeps the selected word of a ROM pointer table.
// A following indirect data read must use the stored pointer.
func (ex *mappingExplorer) followTableDataPointers(loc, next flowLocation, regs registers, ins flowInstruction) {
	if loc.speculative || ins.op.Instruction.Name != cpu6502.StaName ||
		ins.op.Addressing != cpu6502.ZeroPageAddressing && ins.op.Addressing != cpu6502.AbsoluteAddressing {

		return
	}
	end := loc
	end.pc = next.pc
	for _, pointer := range []uint16{ins.operand, samePagePrevious(ins.operand)} {
		table, valid := ex.splitDispatchSource(end, pointer)
		if !valid || !table.interleaved || !ex.tablePointerDataRead(next, table) {
			continue
		}
		index := ex.splitDispatchIndex(end, table, regs)
		if index.known() || index.mask&1 == 0 {
			continue
		}
		ex.followDataPointerEntries(loc, next, regs, table, index)
	}
}

func (ex *mappingExplorer) tablePointerDataRead(loc flowLocation, table splitDispatch) bool {
	for range 8 {
		ins, valid := readFlowInstruction(ex.mem, loc.state, loc.pc)
		if !valid || isUnofficialInstruction(ins.op.Instruction) {
			return false
		}
		if ins.op.Addressing == cpu6502.IndirectYAddressing {
			low, lowAccess := memoryRAM(ex.mem, loc.state, uint16(byte(ins.operand)))
			high, highAccess := memoryRAM(ex.mem, loc.state, uint16(byte(ins.operand+1)))
			return lowAccess&mapper.RAMRead != 0 && highAccess&mapper.RAMRead != 0 &&
				low == table.lowRAM && high == table.highRAM && ins.op.ReadsMemory(cpu6502.MemoryReadInstructions)
		}
		if ins.writesRAM() || ins.endsLinearPrefix() {
			return false
		}
		loc.pc += uint16(ins.size)
	}

	return false
}

func (ex *mappingExplorer) followDataPointerEntries(loc, next flowLocation, regs registers, table splitDispatch,
	index knownByte) {

	entries := ex.tableDataPointers(loc.state, table, index.value&1)
	if !splitDispatchIndexBounded(index, len(entries)*2+int(index.value&1)) {
		return
	}
	for position, entry := range entries {
		offset := byte(position*2) + index.value&1
		if offset&index.mask != index.value {
			continue
		}
		branch := next
		branch.path = ex.dataPointerPath(loc, table.table.low+uint16(offset), table.table.high+uint16(offset))
		branch.speculative = true
		ex.enqueueFrom(loc, branch, table.registers(regs, offset, entry))
	}
}

// tableDataPointers stops at the first invalid word or the first data target.
func (ex *mappingExplorer) tableDataPointers(state mapper.Snapshot, table splitDispatch,
	parity byte) []splitDispatchEntry {

	base := int(min(table.table.low, table.table.high))
	limit := min(base+256, int(cpu6502.InterruptVectorStartAddress))
	var entries []splitDispatchEntry
	for offset := uint16(parity); int(max(table.table.low, table.table.high))+int(offset) < limit; offset += 2 {
		low, lowOK := ex.mem.ReadSnapshot(state, table.table.low+offset)
		high, highOK := ex.mem.ReadSnapshot(state, table.table.high+offset)
		target := uint16(low) | uint16(high)<<8
		if !lowOK || !highOK || target < prgStartAddress || target >= cpu6502.InterruptVectorStartAddress {
			break
		}
		if _, mapped := ex.mem.ReadSnapshot(state, target); !mapped {
			break
		}
		if int(target) >= base {
			limit = min(limit, int(target))
			if int(max(table.table.low, table.table.high))+int(offset) >= limit {
				break
			}
		}

		entries = append(entries, splitDispatchEntry{
			target: target,
			low:    low,
			high:   high,
		})
	}

	return entries
}

// dataPointerPath keeps a selected ROM word through function returns.
// Different source banks and function inputs need separate choices.
func (ex *mappingExplorer) dataPointerPath(loc flowLocation, lowAddress, highAddress uint16) branchPath {
	origin, ok := ex.loopOriginOf(loc)
	if !ok {
		return loc.path
	}
	mapping := ex.views.Mapping(loc.state)
	low, lowKnown := mapping.Physical(lowAddress)
	high, highKnown := mapping.Physical(highAddress)
	if !lowKnown || !highKnown {
		return loc.path
	}
	page := dataPointerPage{
		context:     origin.context,
		code:        origin.physical,
		pc:          origin.pc,
		lowBase:     low &^ 0xff,
		highDelta:   high - low,
		speculative: origin.speculative,
	}
	// One page shares a path span. The byte offset and high-byte distance
	// keep each physical source pair separate.
	index := (branchPath(byte(low)) + 1) * 2
	if base, exists := ex.dataPointerPaths[page]; exists {
		return base + index
	}
	base, allocated := ex.allocateLoopPaths()
	if !allocated {
		return loc.path
	}
	if ex.dataPointerPaths == nil {
		ex.dataPointerPaths = make(map[dataPointerPage]branchPath)
	}

	ex.dataPointerPaths[page] = base

	return base + index
}
