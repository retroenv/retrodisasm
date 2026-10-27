package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// inferredInlineData keeps a reader's parameters out of the return queue.
func (ar *Arch6502) inferredInlineData(address, from uint16) bool {
	if info := ar.mapper.OffsetInfo(address); info != nil && info.CodeHint == program.CodeOffset {
		return false
	}
	if evidence, ok := ar.dis.(codeEvidence); ok && evidence.IsExecutedOpcode(address) {
		return false
	}
	source := ar.mapper.OffsetInfo(from)
	if source == nil || source.Code == "" || source.IsType(program.CodeAsData) {
		return false
	}
	ins, valid := decodeTableInstruction(source.Data)
	if !valid || ins.op.Instruction.Name != cpu6502.JsrName ||
		address != from+uint16(ins.size) || address == ins.operand {

		return false
	}
	mem, ok := ar.mapper.(*mapper.Mapper)
	if !ok {
		return false
	}
	probe := mappingExplorer{
		mem: mem,
	}

	return probe.readsReturnAddressData(mem.Snapshot(), ins.operand)
}
