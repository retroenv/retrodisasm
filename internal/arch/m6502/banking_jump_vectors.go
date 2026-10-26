package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type jumpVector struct {
	address uint16
	target  uint16
}

// followAdjacentJumpVectors checks a module dispatcher followed by JMP stubs.
// Each selected pointer must agree with the pointer bits that are known.
func (ex *mappingExplorer) followAdjacentJumpVectors(loc, next flowLocation, regs registers, jump flowInstruction) {
	if loc.speculative || jump.op.Addressing != cpu6502.IndirectAddressing {
		return
	}
	highAddress := jump.operand&0xff00 | uint16(byte(jump.operand+1))
	lowRAM, lowAccess := memoryRAM(ex.mem, loc.state, jump.operand)
	highRAM, highAccess := memoryRAM(ex.mem, loc.state, highAddress)
	if lowAccess != mapper.RAMRead|mapper.RAMWrite || highAccess != mapper.RAMRead|mapper.RAMWrite {
		return
	}
	vectors := ex.adjacentJumpVectors(loc.state, next.pc)
	if len(vectors) < 2 {
		return
	}
	low := regs.readMemory(ex.mem, loc.state, jump.operand)
	high := regs.readMemory(ex.mem, loc.state, highAddress)
	for index, vector := range vectors {
		target := vector.address
		if !ex.sameModuleBank(loc.state, loc.pc, vector.target) ||
			byte(target)&low.mask != low.value || byte(target>>8)&high.mask != high.value {

			continue
		}
		values := regs
		written := values.ram.written
		values.ram.write(lowRAM, fullyKnown(byte(target)))
		values.ram.write(highRAM, fullyKnown(byte(target>>8)))
		values.ram.written = written
		branch := loc
		branch.speculative = true
		branch.path = ex.dataPointerPath(loc, byte(index))
		next.path = branch.path
		next.speculative = true
		ex.markFlow(branch, vector.target, mapper.EntryLocation)
		ex.followJumpTarget(branch, next, values, jump, target)
	}
}

func (ex *mappingExplorer) adjacentJumpVectors(state mapper.Snapshot, start uint16) []jumpVector {
	var vectors []jumpVector
	for pc := start; int(pc) < int(start)+0x100 && pc/windowSize == start/windowSize; pc += 3 {
		ins, valid := readFlowInstruction(ex.mem, state, pc)
		if !valid || ins.op.Instruction.Name != cpu6502.JmpName ||
			ins.op.Addressing != cpu6502.AbsoluteAddressing || !ex.isExecutable(ins.operand) ||
			!ex.plausibleCode(state, ins.operand) {

			break
		}
		vectors = append(vectors, jumpVector{
			address: pc,
			target:  ins.operand,
		})
	}

	return vectors
}

// sameModuleBank requires the dispatcher and handler to share bank selectors.
func (ex *mappingExplorer) sameModuleBank(state mapper.Snapshot, dispatcher, handler uint16) bool {
	inherited := ex.mem.Inherit(state, 0)
	return ex.mem.Depends(inherited, dispatcher) == ex.mem.Depends(inherited, handler)
}
