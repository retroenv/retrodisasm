package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const cartridgeMemoryStart = 0x6000

// plausibleInferredTransfer checks a transfer at the start of a code entry.
// Direct calls and jumps must target RAM or PRG.
func (ar *Arch6502) plausibleInferredTransfer(address uint16) bool {
	if ar.hasExplicitCode(address) {
		return true
	}
	mem, ok := ar.mapper.(*mapper.Mapper)
	if !ok {
		return true
	}
	ins, mapped := readFlowInstruction(mem, mem.Snapshot(), address)
	if !mapped || ins.op.Addressing != cpu6502.AbsoluteAddressing ||
		ins.op.Instruction.Name != cpu6502.JsrName && ins.op.Instruction.Name != cpu6502.JmpName {

		return true
	}
	if ins.operand >= cartridgeMemoryStart {
		return true
	}
	_, access := mem.RAM(mem.Snapshot(), ins.operand)

	return access&mapper.RAMRead != 0
}

// hasExplicitCode reports an explicit code hint or an executed instruction
// start.
func (ar *Arch6502) hasExplicitCode(address uint16) bool {
	if info := ar.mapper.OffsetInfo(address); info != nil && info.CodeHint == program.CodeOffset {
		return true
	}
	evidence, ok := ar.dis.(codeEvidence)

	return ok && evidence.IsExecutedOpcode(address)
}

// invalidControlTarget stops inferred code that transfers into I/O. Explicit
// code hints and execution evidence keep their normal instruction handling.
func (ar *Arch6502) invalidControlTarget(address uint16) bool {
	if ar.plausibleInferredTransfer(address) {
		return false
	}
	ar.dis.MarkAddressAsUnreachable(address)
	return true
}
