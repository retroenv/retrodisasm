package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const mirroredReturnInstructionLimit = 16

// markMirroredReturn keeps a copied return tail in the previous bank.
// The complete straight-line tail must match and end with RTS or RTI.
// These entries do not establish a CPU return bank.
func (ex *mappingExplorer) markMirroredReturn(before, after mapper.Snapshot, pc uint16) {
	oldPhysical, oldMapped := ex.views.Mapping(before).Physical(pc)
	newPhysical, newMapped := ex.views.Mapping(after).Physical(pc)
	if !oldMapped || !newMapped || oldPhysical == newPhysical {
		return
	}
	for _, address := range ex.mirroredReturnTail(before, after, pc) {
		ex.markFlow(flowLocation{
			state:       before,
			speculative: true,
		}, address, mapper.EntryLocation)
	}
}

func (ex *mappingExplorer) mirroredReturnTail(before, after mapper.Snapshot, pc uint16) []uint16 {
	var addresses []uint16
	for range mirroredReturnInstructionLimit {
		old, oldOK := readFlowInstruction(ex.mem, before, pc)
		next, newOK := readFlowInstruction(ex.mem, after, pc)
		if !oldOK || !newOK || !sameReturnInstruction(ex.mem, old, next) {
			return nil
		}
		addresses = append(addresses, pc)
		if old.op.Instruction.Name == cpu6502.RtsName || old.op.Instruction.Name == cpu6502.RtiName {
			return addresses
		}
		pc += uint16(old.size)
	}

	return nil
}

func sameReturnInstruction(mem *mapper.Mapper, left, right flowInstruction) bool {
	if !plausibleMappedInstruction(mem, left) || left.op.Instruction != right.op.Instruction ||
		left.op.Addressing != right.op.Addressing || left.operand != right.operand {

		return false
	}
	switch left.op.Instruction.Name {
	case cpu6502.RtsName, cpu6502.RtiName:
		return true

	case cpu6502.JsrName, cpu6502.JmpName:
		return false

	default:
		return left.op.Addressing != cpu6502.RelativeAddressing
	}
}
