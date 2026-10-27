package disasm

import (
	"fmt"

	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// branchOperandExpression keeps a traced instruction intact when an
// unexplored target is in its operand. A relative label expression keeps
// the encoded branch valid in a relocatable assembler segment.
func (dis *Disasm) branchOperandExpression(address uint16, info *offset.DisasmOffset) (string, bool) {
	if len(info.Data) != 0 || seedHasAnnotations(info) || dis.IsExploredOpcode(address) || dis.IsExecutedOpcode(address) {
		return "", false
	}
	ownerAddress, owner, found := dis.findInstructionOwner(address)
	if !found || owner.Code == "" ||
		!dis.IsExploredOpcode(ownerAddress) && !dis.IsExecutedOpcode(ownerAddress) && !dis.sequentialCode.Contains(ownerAddress) {

		return "", false
	}
	if owner.Label == "" {
		owner.Label = fmt.Sprintf(labelNaming, ownerAddress)
	}

	return fmt.Sprintf("%s+%d", owner.Label, address-ownerAddress), true
}

func (dis *Disasm) followConditionalTarget(address, from uint16, current instruction.Instruction) bool {
	switch current.Name() {
	case cpu6502.BccName, cpu6502.BcsName, cpu6502.BeqName, cpu6502.BneName,
		cpu6502.BmiName, cpu6502.BplName, cpu6502.BvcName, cpu6502.BvsName:
	default:
		return false
	}
	// The same physical bytes can be code at another CPU origin. This
	// supplies an instruction boundary, not a mapper transition.

	code := dis.knownPhysical
	if dis.speculativeFlow {
		code = dis.exploredPhysical
	}

	if physical, mapped := dis.mapper.Resolve(address); mapped && code.Contains(physical) {
		return true
	}
	// A guessed bank is not evidence for another unexplored entry.
	physical, mapped := dis.mapper.Resolve(from)
	allowed := mapped && dis.knownExplored.Contains(codeKey(physical, from))
	if !allowed && dis.speculativeFlow {
		validator, ok := dis.arch.(speculativeBranchValidator)
		allowed = ok && validator.AllowSpeculativeBranch(from)
	}

	if allowed {
		dis.AddInferredAddressToParse(address, from)
	}

	return false
}

type speculativeBranchValidator interface {
	AllowSpeculativeBranch(from uint16) bool
}
