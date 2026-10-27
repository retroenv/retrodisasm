package disasm

import (
	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrodisasm/internal/program"
)

func (dis *Disasm) canQueueAddress(address, from uint16, current instruction.Instruction, branch bool) bool {
	if dis.IsProtectedOperand(address) || dis.deferOperandCall(address, from, current, branch) {
		return false
	}
	if current != nil && !branch && !dis.followsMappingFlow(address, from) {
		return false
	}
	if branch {
		dis.addUnmappedExplorationEntry(address, from, current == nil)
	}

	return dis.isValidCodeAddress(address) && dis.followsInferredTable(address, from, current, branch)
}

// deferOperandCall waits for current paths before a call claims a possible
// instruction operand. Guessed starts do not prove overlapping code.
func (dis *Disasm) deferOperandCall(address, from uint16, current instruction.Instruction, branch bool) bool {
	if !branch || current == nil || !current.IsCall() ||
		dis.IsExecutedOpcode(address) || dis.IsKnownExploredOpcode(address) {

		return false
	}
	if info := dis.mapper.OffsetInfo(address); info != nil && info.CodeHint == program.CodeOffset {
		return false
	}
	selection, modeled := dis.arch.(callMappingChecker)
	if dis.isAnyExplored(address) && (!modeled || !selection.CallSelectsOtherBank(from, address)) {
		return false
	}
	checker, ok := dis.arch.(exploredOperandChecker)
	if !ok || !checker.IsExploredOperand(address, dis.isAnyExplored) {
		return false
	}
	dis.AddInferredAddressToParse(address, from)

	return true
}

func (dis *Disasm) isAnyExplored(address uint16) bool {
	physical, ok := dis.mapper.Resolve(address)
	return ok && !dis.unreachableAddresses.Contains(address) && dis.explored.Contains(codeKey(physical, address))
}

type callMappingChecker interface {
	CallSelectsOtherBank(from, target uint16) bool
}
