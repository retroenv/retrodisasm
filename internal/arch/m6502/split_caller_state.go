package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// tableValue records an indexed ROM load and the version of its index.
type tableValue struct {
	address uint16
	index   valueSource
	version uint8
	// offset is the sum of the index steps since the start of the version.
	offset int8
	// load is the address of a load in the caller. It is zero for a load in
	// the helper.
	load uint16
}

// splitCallerState follows the register and pointer values of a caller and
// its table helper.
type splitCallerState struct {
	mem   *mapper.Mapper
	state mapper.Snapshot

	// pointer holds the physical RAM bytes of the jump pointer, and bytes
	// holds the table loads that the code stored to them.
	pointer [2]uint16
	bytes   [2]tableValue

	values   [4]tableValue
	versions [4]uint8
	offsets  [4]int8

	// pc is the address of the current caller instruction. It is zero for
	// helper instructions.
	pc uint16
}

// callerWordTable holds the table bytes of words that a caller loads. low
// and high are the bases of the two pointer bytes for the table offset.
// first is the address of the first load, and step is the index change
// between the two loads.
type callerWordTable struct {
	low, high uint16
	first     uint16
	step      int8
}

func newSplitCallerState(mem *mapper.Mapper, pointer uint16) (splitCallerState, bool) {
	trace := splitCallerState{
		mem:   mem,
		state: mem.Snapshot(),
	}
	for i, address := range []uint16{pointer, samePageNext(pointer)} {
		physical, access := mem.RAM(trace.state, address)
		if access&(mapper.RAMRead|mapper.RAMUnknown) == 0 {
			return splitCallerState{}, false
		}
		// JSR can replace either pointer byte in the stack page.
		if isStackRAM(physical) {
			return splitCallerState{}, false
		}
		trace.pointer[i] = physical
	}

	return trace, trace.pointer[0] != trace.pointer[1]
}

func (trace *splitCallerState) apply(ins flowInstruction) bool {
	switch ins.op.Instruction.Name {
	case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
		trace.load(ins)
	case cpu6502.StaName, cpu6502.StxName, cpu6502.StyName:
		return trace.store(ins)
	case cpu6502.TaxName, cpu6502.TayName, cpu6502.TxaName, cpu6502.TyaName:
		trace.transfer(ins)
	case cpu6502.InxName:
		trace.step(entryX, 1)
	case cpu6502.DexName:
		trace.step(entryX, -1)
	case cpu6502.InyName:
		trace.step(entryY, 1)
	case cpu6502.DeyName:
		trace.step(entryY, -1)
	case cpu6502.NopName, cpu6502.ClcName, cpu6502.SecName, cpu6502.CliName,
		cpu6502.SeiName, cpu6502.CldName, cpu6502.SedName, cpu6502.ClvName,
		cpu6502.CmpName, cpu6502.CpxName, cpu6502.CpyName, cpu6502.BitName:
	default:
		return false
	}

	return true
}

// applyCaller applies an instruction of the caller. A push does not change
// the registers or the jump pointer, because the pointer is not in the stack
// page. The helper cannot push, because it must keep the return address.
func (trace *splitCallerState) applyCaller(ins flowInstruction) bool {
	switch ins.op.Instruction.Name {
	case cpu6502.PhaName, cpu6502.PhpName:
		return true
	default:
		return trace.apply(ins)
	}
}

func (trace *splitCallerState) load(ins flowInstruction) {
	destination := entryA
	switch ins.op.Instruction.Name {
	case cpu6502.LdxName:
		destination = entryX
	case cpu6502.LdyName:
		destination = entryY
	}

	var value tableValue
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing:
		value.index = entryX
	case cpu6502.AbsoluteYAddressing:
		value.index = entryY
	}

	if value.index != noEntry {
		value.address = ins.operand
		value.version = trace.versions[value.index]
		value.offset = trace.offsets[value.index]
		value.load = trace.pc
	}

	trace.write(destination, value)
}

func (trace *splitCallerState) transfer(ins flowInstruction) {
	var source, destination valueSource
	switch ins.op.Instruction.Name {
	case cpu6502.TaxName:
		source = entryA
		destination = entryX

	case cpu6502.TayName:
		source = entryA
		destination = entryY

	case cpu6502.TxaName:
		source = entryX
		destination = entryA

	case cpu6502.TyaName:
		source = entryY
		destination = entryA
	}

	trace.write(destination, trace.values[source])
}

func (trace *splitCallerState) write(destination valueSource, value tableValue) {
	trace.versions[destination]++
	trace.offsets[destination] = 0
	trace.values[destination] = value
}

// step adds one or subtracts one from an index register. The version stays
// the same, so that loads before and after the step can use the same index.
// The register no longer holds a table value.
func (trace *splitCallerState) step(register valueSource, delta int8) {
	trace.values[register] = tableValue{}
	trace.offsets[register] += delta
}

func (trace *splitCallerState) store(ins flowInstruction) bool {
	if ins.op.Addressing != cpu6502.AbsoluteAddressing && ins.op.Addressing != cpu6502.ZeroPageAddressing {
		return false
	}
	address, access := trace.mem.RAM(trace.state, ins.operand)
	if access&(mapper.RAMWrite|mapper.RAMUnknown) == 0 {
		return false
	}
	source := entryA
	switch ins.op.Instruction.Name {
	case cpu6502.StxName:
		source = entryX
	case cpu6502.StyName:
		source = entryY
	}

	for i, pointer := range trace.pointer {
		if address == pointer {
			trace.bytes[i] = trace.values[source]
		}
	}

	return true
}

func (trace *splitCallerState) reset() {
	trace.values = [4]tableValue{}
	trace.bytes = [2]tableValue{}
	trace.versions = [4]uint8{}
	trace.offsets = [4]int8{}
}

func (trace *splitCallerState) table() (splitJumpTable, bool) {
	low := trace.bytes[0]
	high := trace.bytes[1]
	if low.index == noEntry || low.index != high.index || low.version != high.version || low.offset != high.offset {
		return splitJumpTable{}, false
	}
	return splitTableRanges(low.address, high.address)
}

// wordTable returns adjacent table bytes that the caller loads with one index
// register. The bases are for the table offset that steppedTableIndex
// returns for the index of the first load.
func (trace *splitCallerState) wordTable() (callerWordTable, bool) {
	first, second, ok := trace.callerLoads()
	if !ok {
		return callerWordTable{}, false
	}
	step := int(second.offset) - int(first.offset)
	if !adjacentTableLoads(first.address, second.address, step) {
		return callerWordTable{}, false
	}

	// A decrement reads the word one byte before the first load.
	shift := 0
	if step < 0 {
		shift = 1
	}

	base := func(value tableValue) uint16 {
		return uint16(int(value.address) + int(value.offset) - int(first.offset) + shift)
	}

	return callerWordTable{
		low:   base(trace.bytes[0]),
		high:  base(trace.bytes[1]),
		first: first.load,
		step:  int8(step),
	}, true
}

// callerLoads returns the loads of the two pointer bytes in program order.
// Both loads must be in the caller and use the same index version.
func (trace *splitCallerState) callerLoads() (tableValue, tableValue, bool) {
	low := trace.bytes[0]
	high := trace.bytes[1]
	if low.index == noEntry || low.index != high.index || low.version != high.version ||
		low.load == 0 || high.load == 0 || low.load == high.load {

		return tableValue{}, tableValue{}, false
	}
	if high.load < low.load {
		return high, low, true
	}

	return low, high, true
}

// adjacentTableLoads reports whether two loads read the two bytes of one word.
// They can read adjacent arrays with the same index, or one array with an
// index step of one between them.
func adjacentTableLoads(first, second uint16, step int) bool {
	switch step {
	case 0:
		return max(first, second)-min(first, second) == 1
	case 1, -1:
		return first == second
	default:
		return false
	}
}
