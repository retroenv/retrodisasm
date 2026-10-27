package disasm

import "github.com/retroenv/retrodisasm/internal/program"

// IsKnownExploredOpcode reports a start reached without a bank guess.
func (dis *Disasm) IsKnownExploredOpcode(address uint16) bool {
	physical, ok := dis.mapper.Resolve(address)
	return ok && !dis.unreachableAddresses.Contains(address) && dis.knownExplored.Contains(codeKey(physical, address))
}

// isKnownExploredOperand checks known boundaries before parsing reaches them.
// Known starts and explicit code hints can establish overlapping code.
func (dis *Disasm) isKnownExploredOperand(address uint16) bool {
	if dis.IsExecutedOpcode(address) || dis.IsKnownExploredOpcode(address) {
		return false
	}
	if info := dis.mapper.OffsetInfo(address); info != nil && info.CodeHint == program.CodeOffset {
		return false
	}
	checker, ok := dis.arch.(exploredOperandChecker)

	return ok && checker.IsExploredOperand(address, dis.IsKnownExploredOpcode)
}

type exploredOperandChecker interface {
	IsExploredOperand(address uint16, isOpcode func(uint16) bool) bool
}
