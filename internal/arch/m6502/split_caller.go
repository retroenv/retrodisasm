package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// followCallerSplitTable follows a split table supplied to a linear helper.
// The helper ends with an indirect jump and keeps the JSR return address.
// The caller can also load the two pointer bytes from a table of words.
func (ar *Arch6502) followCallerSplitTable(address, destination uint16, call *offset.DisasmOffset) {
	mem, ok := ar.mapper.(*mapper.Mapper)
	if !ok {
		return
	}
	helper := ar.callTableHelper(mem, destination)
	if !helper.valid {
		return
	}
	trace, ok := newSplitCallerState(mem, helper.pointer)
	if !ok {
		return
	}
	ar.applyCallerContext(&trace, address, call)
	for _, ins := range helper.code {
		if !trace.apply(ins) {
			return
		}
	}

	table, ok := trace.table()
	if ok && min(table.low, table.high) >= ar.codeBaseAddress {
		ar.followSplitTableEntries(table)
		return
	}
	if words, ok := trace.wordTable(); ok {
		ar.followCallerWordTable(words)
	}
}

// applyCallerContext applies the caller instructions before the call. A gap
// in the instructions or an unsupported instruction discards earlier sources.
func (ar *Arch6502) applyCallerContext(trace *splitCallerState, address uint16, call *offset.DisasmOffset) {
	context, addresses := ar.jumpEngine.JumpContextInfo(address, call)
	end := uint16(0)
	for i, info := range context {
		if addresses[i] != end {
			trace.reset()
		}

		trace.pc = addresses[i]
		ins, decoded := decodeTableInstruction(info.Data)
		if info.Opcode == nil || !decoded || !trace.applyCaller(ins) {
			trace.reset()
		}

		end = addresses[i] + uint16(len(info.Data))
	}

	if end != address {
		trace.reset()
	}

	trace.pc = 0
}

// followCallerWordTable follows a table of words that a caller loads. The
// index at the first load must select complete words.
func (ar *Arch6502) followCallerWordTable(table callerWordTable) {
	info := ar.mapper.OffsetInfo(table.first)
	if info == nil || len(info.Data) == 0 || min(table.low, table.high) < ar.codeBaseAddress {
		return
	}
	index := ar.callbackTableIndex(table.first, info.Data[0], info.Context)
	index = steppedTableIndex(index, table.step)
	if wordAligned(index) {
		ar.followInterleavedTableEntries(table.low, table.high, index)
	}
}

// callTableHelper caches the code in one ROM window. A helper that crosses
// the window can depend on another mapping and is not part of this cache.
func (ar *Arch6502) callTableHelper(mem *mapper.Mapper, destination uint16) callTableHelper {
	physical, mapped := mem.Resolve(destination)
	if !mapped || destination < ar.codeBaseAddress {
		return callTableHelper{}
	}
	key := callTableKey{
		physical: physical,
		address:  destination,
		state:    mem.Snapshot(),
	}
	if helper, found := ar.tableHelpers[key]; found {
		return helper
	}
	helper := ar.readCallTableHelper(mem, destination)
	if ar.tableHelpers == nil {
		ar.tableHelpers = make(map[callTableKey]callTableHelper)
	}

	ar.tableHelpers[key] = helper

	return helper
}

func (ar *Arch6502) readCallTableHelper(mem *mapper.Mapper, start uint16) callTableHelper {
	var helper callTableHelper
	check := splitCallerState{
		mem:   mem,
		state: mem.Snapshot(),
	}
	for pc := int(start); pc-int(start) < jumpEngineMaxContextSize; {
		ins, ok := ar.readTableInstruction(uint16(pc))
		if !ok || pc+ins.size-int(start) > jumpEngineMaxContextSize ||
			(pc+ins.size-1)/windowSize != int(start)/windowSize {

			return callTableHelper{}
		}
		if ins.op.Instruction.Name == cpu6502.JmpName {
			if ins.op.Addressing != cpu6502.IndirectAddressing {
				return callTableHelper{}
			}
			helper.pointer = ins.operand
			_, valid := newSplitCallerState(mem, helper.pointer)
			if !valid {
				return callTableHelper{}
			}
			helper.valid = true

			return helper
		}
		if ins.applyStack(registers{}).unknown || !check.apply(ins) {
			return callTableHelper{}
		}
		helper.code = append(helper.code, ins)
		pc += ins.size
	}

	return callTableHelper{}
}

func (ar *Arch6502) readTableInstruction(address uint16) (flowInstruction, bool) {
	code, err := ar.dis.ReadMemory(address)
	if err != nil {
		return flowInstruction{}, false
	}
	op := cpu6502.Opcodes[code]
	if op.Instruction == nil || op.Instruction.Unofficial {
		return flowInstruction{}, false
	}
	size := flowInstructionSize(op)
	if int(address)+size > int(ar.LastCodeAddress()) {
		return flowInstruction{}, false
	}
	data := [cpu6502.MaxOpcodeSize]byte{code}
	for i := 1; i < size; i++ {
		value, err := ar.dis.ReadMemory(address + uint16(i))
		if err != nil {
			return flowInstruction{}, false
		}
		data[i] = value
	}

	return decodeTableInstruction(data[:size])
}

type callTableHelper struct {
	code    []flowInstruction
	pointer uint16
	valid   bool
}

type callTableKey struct {
	physical int
	address  uint16
	state    mapper.Snapshot
}

func decodeTableInstruction(data []byte) (flowInstruction, bool) {
	if len(data) == 0 {
		return flowInstruction{}, false
	}
	op := cpu6502.Opcodes[data[0]]
	if op.Instruction == nil || op.Instruction.Unofficial {
		return flowInstruction{}, false
	}
	size := flowInstructionSize(op)
	if len(data) != size {
		return flowInstruction{}, false
	}
	ins := flowInstruction{
		op:   op,
		size: size,
	}
	for i := 1; i < size; i++ {
		ins.operand |= uint16(data[i]) << (8 * (i - 1))
	}

	return ins, true
}
