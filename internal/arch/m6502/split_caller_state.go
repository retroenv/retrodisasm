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
	case cpu6502.InxName, cpu6502.DexName:
		trace.write(entryX, tableValue{})
	case cpu6502.InyName, cpu6502.DeyName:
		trace.write(entryY, tableValue{})
	case cpu6502.NopName, cpu6502.ClcName, cpu6502.SecName, cpu6502.CliName,
		cpu6502.SeiName, cpu6502.CldName, cpu6502.SedName, cpu6502.ClvName,
		cpu6502.CmpName, cpu6502.CpxName, cpu6502.CpyName, cpu6502.BitName:
	default:
		return false
	}

	return true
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
	trace.values[destination] = value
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
}

func (trace *splitCallerState) table() (splitJumpTable, bool) {
	low := trace.bytes[0]
	high := trace.bytes[1]
	if low.index == noEntry || low.index != high.index || low.version != high.version {
		return splitJumpTable{}, false
	}
	return splitTableRanges(low.address, high.address)
}
