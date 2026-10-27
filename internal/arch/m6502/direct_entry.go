package m6502

import (
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// directTransferTarget checks code evidence from a parsed direct transfer.
// The encoded target must match. Data and indirect transfers supply no proof.
func directTransferTarget(info *offset.DisasmOffset, from, target uint16) bool {
	if info == nil || info.Code == "" || info.Opcode == nil ||
		!info.IsType(program.CodeOffset) || info.IsType(program.CodeAsData) {

		return false
	}
	ins, valid := decodeTableInstruction(info.Data)
	if !valid {
		return false
	}
	switch ins.op.Addressing {
	case cpu6502.AbsoluteAddressing:
		name := ins.op.Instruction.Name
		return (name == cpu6502.JsrName || name == cpu6502.JmpName) && ins.operand == target

	case cpu6502.RelativeAddressing:
		return relativeBranchTarget(from, byte(ins.operand)) == target
	default:
		return false
	}
}
