package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// allowedTransferTarget prevents a guessed transfer from establishing an
// unofficial instruction start. Known transfers and explicit code evidence
// can establish such an entry. Unmapped targets use the normal bank probe.
func (ex *mappingExplorer) allowedTransferTarget(state mapper.Snapshot, address uint16, speculative bool) bool {
	if !speculative {
		return true
	}
	physical := physicalOffset(ex.views.Mapping(state), address)
	if ex.isCodeCandidate(ex.codeHint(address), physical) {
		return true
	}
	value, mapped := ex.mem.ReadSnapshot(state, address)
	if !mapped {
		return true
	}
	ins := cpu6502.Opcodes[value].Instruction

	return ins != nil && !ins.Unofficial && ins.Name != cpu6502.KilName
}

// endsInlineCall stops the code check before a dispatcher's inline table.
// After a call or bank write, only a fixed bank can supply the helper.
func (ex *mappingExplorer) endsInlineCall(state mapper.Snapshot, ins flowInstruction, unchanged bool) bool {
	if ins.op.Instruction.Name != cpu6502.JsrName {
		return false
	}
	if !unchanged {
		state = ex.mem.Inherit(state, 0)
	}

	return ex.inlineJumpDispatcher(state, ins.operand)
}

// inlineJumpDispatcher checks a short linear helper that removes the return
// address and ends with an indirect jump. Such a helper cannot return to its
// inline table. Calls, branches, and bank writes make the result unknown.
func (ex *mappingExplorer) inlineJumpDispatcher(state mapper.Snapshot, start uint16) bool {
	depth := 0
	for size := 0; size < jumpEngineMaxContextSize; {
		ins, ok := readFlowInstruction(ex.mem, state, start+uint16(size))
		if !ok || !plausibleMappedInstruction(ex.mem, ins) || size+ins.size >= jumpEngineMaxContextSize {
			return false
		}
		if ins.op.Instruction.Name == cpu6502.JmpName {
			return ins.op.Addressing == cpu6502.IndirectAddressing && depth <= -2
		}
		if ins.op.Addressing == cpu6502.RelativeAddressing || ex.changesJumpMapping(ins) {
			return false
		}
		switch ins.op.Instruction.Name {
		case cpu6502.PhaName, cpu6502.PhpName:
			depth++
		case cpu6502.PlaName:
			depth--

		case cpu6502.PlpName:
			if depth <= 0 {
				return false
			}
			depth--

		case cpu6502.TxsName, cpu6502.RtsName, cpu6502.RtiName:
			return false
		}

		size += ins.size
	}

	return false
}
