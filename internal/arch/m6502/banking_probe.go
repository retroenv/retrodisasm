package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// allowedTransferTarget checks the code prefix of a guessed transfer.
// Known transfers and explicit code evidence can enter unofficial code.
// Unmapped targets use the normal bank probe.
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

	return ins != nil && !ins.Unofficial && ins.Name != cpu6502.KilName && ex.plausibleTransferPrefix(state, address)
}

// endsInlineCall stops the code check before inline table or reader data.
// After a call or bank write, only a fixed bank can supply the helper.
func (ex *mappingExplorer) endsInlineCall(state mapper.Snapshot, ins flowInstruction, unchanged bool) bool {
	if ins.op.Instruction.Name != cpu6502.JsrName {
		return false
	}
	if !unchanged {
		state = ex.mem.Inherit(state, 0)
	}

	return ex.inlineJumpDispatcher(state, ins.operand) || ex.readsReturnAddressData(state, ins.operand)
}

// inlineJumpDispatcher checks a short linear helper that removes the return
// address and ends with an indirect jump. Such a helper cannot return to its
// inline table. Calls, branches, and bank writes make the result unknown. A
// helper that jumps to the address after its call is not a dispatcher.
func (ex *mappingExplorer) inlineJumpDispatcher(state mapper.Snapshot, start uint16) bool {
	depth := 0
	for size := 0; size < jumpEngineMaxContextSize; {
		ins, ok := readFlowInstruction(ex.mem, state, start+uint16(size))
		if !ok || !plausibleMappedInstruction(ex.mem, ins) || size+ins.size >= jumpEngineMaxContextSize {
			return false
		}
		if ins.op.Instruction.Name == cpu6502.JmpName {
			return ex.inlineDispatcherJump(state, start, start+uint16(size), ins, depth)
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

// inlineDispatcherJump checks the final jump of a linear helper. The jump
// must be indirect after the helper removes the return address, and it must
// not go to the address after the call.
func (ex *mappingExplorer) inlineDispatcherJump(state mapper.Snapshot, start, jump uint16, ins flowInstruction,
	depth int) bool {

	return ins.op.Addressing == cpu6502.IndirectAddressing && depth <= -2 && !ex.continuesAfterCall(state, start, jump)
}

// plausibleTransferPrefix checks a straight code prefix before its first
// control transfer or bank write. A call can have inline data after it.
func (ex *mappingExplorer) plausibleTransferPrefix(state mapper.Snapshot, pc uint16) bool {
	stack := codePrefixStack{}
	for range plausibleInstructions {
		if _, mapped := ex.mem.ReadSnapshot(state, pc); !mapped {
			return true
		}
		ins, valid := readFlowInstruction(ex.mem, state, pc)
		if !valid || !plausibleMappedInstruction(ex.mem, ins) || !stack.accept(ins) {
			return false
		}
		if ins.op.Addressing == cpu6502.RelativeAddressing || ex.changesJumpMapping(ins) ||
			cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) {

			return true
		}
		if ex.mem.HasLatchReads() {
			reads := ins.latchReads(registers{})
			for _, read := range reads.addresses[:reads.count] {
				if next, _ := ex.mem.ReadBankLatch(state, read.address, read.mask); next != state {
					return true
				}
			}
		}

		pc += uint16(ins.size)
	}

	return true
}
