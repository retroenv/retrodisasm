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
	lowRAM, highRAM, writable := indirectRAMPointer(ex.mem, loc.state, jump.operand)
	if !writable {
		return
	}
	vectors := ex.adjacentJumpVectors(loc.state, next.pc)
	if len(vectors) < 2 {
		return
	}
	low := regs.readMemory(ex.mem, loc.state, jump.operand)
	high := regs.readMemory(ex.mem, loc.state, samePageNext(jump.operand))
	for _, vector := range vectors {
		target := vector.address
		if !sameModuleBank(ex.mem, loc.state, loc.pc, vector.target) ||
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
		branch.path = ex.dataPointerPath(loc, vector.address+1, vector.address+2)
		next.path = branch.path
		next.speculative = true
		ex.markFlow(branch, vector.target, mapper.EntryLocation)
		ex.followJumpTarget(branch, next, values, jump, target)
	}
}

func (ex *mappingExplorer) adjacentJumpVectors(state mapper.Snapshot, start uint16) []jumpVector {
	var vectors []jumpVector
	for pc := start; int(pc) < int(start)+moduleVectorBytes && pc/windowSize == start/windowSize; pc += 3 {
		vector, valid := readJumpStub(ex.mem, state, pc)
		if !valid || !ex.isExecutable(vector.target) || !ex.plausibleCode(state, vector.target) {
			break
		}
		vectors = append(vectors, vector)
	}

	return vectors
}

// readJumpStub reads a JMP instruction with an absolute target at pc.
func readJumpStub(mem *mapper.Mapper, state mapper.Snapshot, pc uint16) (jumpVector, bool) {
	ins, valid := readFlowInstruction(mem, state, pc)
	vector := jumpVector{
		address: pc,
		target:  ins.operand,
	}

	return vector, valid && ins.op.Instruction.Name == cpu6502.JmpName && ins.op.Addressing == cpu6502.AbsoluteAddressing
}

// indirectRAMPointer resolves the two pointer bytes that an indirect JMP
// reads. Both bytes must be readable and writable CPU RAM.
func indirectRAMPointer(mem *mapper.Mapper, state mapper.Snapshot, pointer uint16) (uint16, uint16, bool) {
	low, lowAccess := memoryRAM(mem, state, pointer)
	high, highAccess := memoryRAM(mem, state, samePageNext(pointer))

	return low, high, lowAccess == mapper.RAMRead|mapper.RAMWrite && highAccess == mapper.RAMRead|mapper.RAMWrite
}

// sameModuleBank requires the dispatcher and handler to share bank selectors.
func sameModuleBank(mem *mapper.Mapper, state mapper.Snapshot, dispatcher, handler uint16) bool {
	inherited := mem.Inherit(state, 0)
	return mem.Depends(inherited, dispatcher) == mem.Depends(inherited, handler)
}
