package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

// branchCondition records a flag result supplied by the preceding branch edge.
// A separate entry at the same address has no such condition.
type branchCondition uint8

const (
	branchUnknown branchCondition = iota
	branchCarryClear
	branchCarrySet
	branchZeroClear
	branchZeroSet
	branchNegativeClear
	branchNegativeSet
	branchOverflowClear
	branchOverflowSet
)

var takenBranchConditions = map[string]branchCondition{
	cpu6502.BccName: branchCarryClear,
	cpu6502.BcsName: branchCarrySet,
	cpu6502.BneName: branchZeroClear,
	cpu6502.BeqName: branchZeroSet,
	cpu6502.BplName: branchNegativeClear,
	cpu6502.BmiName: branchNegativeSet,
	cpu6502.BvcName: branchOverflowClear,
	cpu6502.BvsName: branchOverflowSet,
}

func (bc branchCondition) join(other branchCondition) branchCondition {
	if bc == other {
		return bc
	}
	return branchUnknown
}

func (ins flowInstruction) branchOutcome(regs registers) (taken, known bool) {
	want := takenBranchConditions[ins.op.Instruction.Name]
	if want != branchUnknown {
		if regs.condition == want {
			return true, true
		}
		if regs.condition == want.opposite() {
			return false, true
		}
	}

	return branchTaken(ins.op.Instruction.Name, regs.nz, regs.carry)
}

// opposite uses adjacent clear/set pairs for each tested flag.
func (bc branchCondition) opposite() branchCondition {
	if bc == branchUnknown {
		return branchUnknown
	}
	if bc%2 == 0 {
		return bc - 1
	}
	return bc + 1
}

// successorCondition follows the tested flag into another conditional branch.
// Guessed paths do not establish instruction boundaries for this refinement.
func (ex *mappingExplorer) successorCondition(loc flowLocation, pc uint16, name string, taken bool) branchCondition {
	if loc.speculative {
		return branchUnknown
	}
	next, ok := readFlowInstruction(ex.mem, loc.state, pc)
	if !ok || next.op.Addressing != cpu6502.RelativeAddressing {
		return branchUnknown
	}
	switch next.op.Instruction.Name {
	case name:
	case complementaryBranches[name]:
	default:
		return branchUnknown
	}

	condition := takenBranchConditions[name]
	if !taken {
		condition = condition.opposite()
	}

	return condition
}
