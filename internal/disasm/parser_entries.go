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
		if current.IsCall() && !dis.IsKnownExploredOpcode(from) {
			dis.AddInferredAddressToParse(address, from)
		}

		return false
	}
	if branch {
		dis.addUnmappedExplorationEntry(address, from, current == nil)
	}

	if !dis.isValidCodeAddress(address) {
		return false
	}
	if dis.deferGuessedCall(address, from, current, branch) {
		return false
	}

	return dis.allowsSpeculativeContinuation(address, from, branch) &&
		dis.followsInferredTable(address, from, current, branch)
}

func (dis *Disasm) allowsSpeculativeContinuation(address, from uint16, branch bool) bool {
	if branch || !dis.speculativeFlow {
		return true
	}
	checker, ok := dis.arch.(speculativeContinuationValidator)

	return !ok || checker.AllowSpeculativeContinuation(address, from)
}

// deferGuessedCall keeps an unchecked call from setting a label before the
// remaining initial paths identify the instruction owner.
func (dis *Disasm) deferGuessedCall(address, from uint16, current instruction.Instruction, branch bool) bool {
	if !branch || current == nil || !current.IsCall() || !dis.speculativeFlow {
		return false
	}

	return !dis.followsExploredFlow(address, from, current, branch)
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
	if dis.callMaySelectOtherBank(from, address) {
		dis.AddInferredAddressToParse(address, from)
		return true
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

func (dis *Disasm) callMaySelectOtherBank(from, target uint16) bool {
	checker, ok := dis.arch.(callBankEffectChecker)
	return ok && !dis.IsKnownExploredOpcode(from) && checker.CallMaySelectOtherBank(from, target)
}

func (dis *Disasm) isAnyExplored(address uint16) bool {
	physical, ok := dis.mapper.Resolve(address)
	key := codeKey(physical, address)
	return ok && !dis.unreachableAddresses.Contains(address) && dis.explored.Contains(key) && !dis.entryOnly.Contains(key)
}

type callMappingChecker interface {
	CallSelectsOtherBank(from, target uint16) bool
}

type callBankEffectChecker interface {
	CallMaySelectOtherBank(from, target uint16) bool
}

type speculativeContinuationValidator interface {
	AllowSpeculativeContinuation(address, from uint16) bool
}
