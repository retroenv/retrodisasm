package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// followTableDataPointers keeps the selected word of a ROM pointer table.
// A following indirect data read must use the stored pointer.
func (ex *mappingExplorer) followTableDataPointers(loc, next flowLocation, regs registers, ins flowInstruction) {
	if loc.speculative || ins.op.Instruction.Name != cpu6502.StaName ||
		ins.op.Addressing != cpu6502.ZeroPageAddressing && ins.op.Addressing != cpu6502.AbsoluteAddressing {

		return
	}
	end := loc
	end.pc = next.pc
	for _, pointer := range []uint16{ins.operand, ins.operand&0xff00 | uint16(byte(ins.operand-1))} {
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
		if ins.writesRAM() || ins.op.Addressing == cpu6502.RelativeAddressing ||
			ins.op.Instruction.Name == cpu6502.JsrName ||
			cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) {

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
		branch.path = ex.dataPointerPath(loc, offset)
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

// dataPointerPath keeps a selected data pointer through function returns.
func (ex *mappingExplorer) dataPointerPath(loc flowLocation, index byte) branchPath {
	physical, mapped := ex.views.Mapping(loc.state).Physical(loc.pc)
	if !mapped {
		return loc.path
	}
	origin := loopOrigin{
		context:     loc.context,
		physical:    physical,
		pc:          loc.pc,
		speculative: loc.speculative,
	}
	paths := ex.loopPaths[origin]
	if paths == nil {
		base := ex.nextLoopPath + loopPathSpan
		if base < ex.nextLoopPath || base > ^branchPath(0)-(loopPathSpan-1) {
			return loc.path
		}
		if ex.loopPaths == nil {
			ex.loopPaths = make(map[loopOrigin]*loopPaths)
		}

		ex.nextLoopPath = base
		paths = &loopPaths{base: base}
		ex.loopPaths[origin] = paths
	}

	return paths.base + (branchPath(index)+1)*2
}
