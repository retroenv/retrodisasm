package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const moduleVectorBytes = 0x100

// recordModuleVectors keeps the code entries of a module table. A known
// dispatcher must precede at least two JMP stubs in the same bank. These
// functions start with unknown inputs, independent of the observed calls.
func (ar *Arch6502) recordModuleVectors(address uint16, info *offset.DisasmOffset) {
	if !ar.exploredEntries || info.Opcode.Addressing() != int(cpu6502.IndirectAddressing) || len(info.Data) != 3 {
		return
	}
	evidence, known := ar.dis.(codeEvidence)
	if !known || !evidence.IsKnownExploredOpcode(address) {
		return
	}
	mem, mapped := ar.mapper.(*mapper.Mapper)
	if !mapped {
		return
	}
	state := mem.Snapshot()
	pointer := binary.LittleEndian.Uint16(info.Data[1:])
	high := pointer&0xff00 | uint16(byte(pointer+1))
	_, lowAccess := memoryRAM(mem, state, pointer)
	_, highAccess := memoryRAM(mem, state, high)
	if lowAccess != mapper.RAMRead|mapper.RAMWrite || highAccess != mapper.RAMRead|mapper.RAMWrite {
		return
	}
	candidates := moduleVectorEntries(mem, state, address+3)
	vectors := candidates[:0]
	for _, vector := range candidates {
		if ar.moduleVectorAllowed(mem, state, address, vector) {
			vectors = append(vectors, vector)
		}
	}

	if len(vectors) < 2 {
		return
	}
	for _, vector := range vectors {
		ar.dis.AddAddressToParse(vector.address, vector.address, address, nil, true)
		ar.dis.AddAddressToParse(vector.target, vector.target, vector.address, nil, true)
	}
}

func (ar *Arch6502) moduleVectorAllowed(mem *mapper.Mapper, state mapper.Snapshot, from uint16,
	vector jumpVector) bool {

	if vector.target < prgStartAddress || vector.target >= cpu6502.InterruptVectorStartAddress {
		return false
	}
	stub := ar.mapper.OffsetInfo(vector.address)
	info := ar.mapper.OffsetInfo(vector.target)
	target, valid := readFlowInstruction(mem, state, vector.target)

	return valid && plausibleInstruction(target) &&
		int(vector.target)+target.size <= int(cpu6502.InterruptVectorStartAddress) &&
		sameModuleBank(mem, state, from, vector.target) && stub != nil && info != nil &&
		stub.CodeHint != program.DataOffset && info.CodeHint != program.DataOffset
}

// moduleVectorEntries checks the contiguous JMP records. An unused slot
// can point to data. It must not hide later records of the same table.
func moduleVectorEntries(mem *mapper.Mapper, state mapper.Snapshot, start uint16) []jumpVector {
	var vectors []jumpVector
	end := min(int(start)+moduleVectorBytes, int(cpu6502.InterruptVectorStartAddress))
	for pc := start; int(pc)+3 <= end && pc/windowSize == start/windowSize; pc += 3 {
		info := mem.OffsetInfo(pc)
		if info == nil || info.CodeHint == program.DataOffset {
			break
		}
		stub, valid := readFlowInstruction(mem, state, pc)
		if !valid || stub.op.Instruction.Name != cpu6502.JmpName ||
			stub.op.Addressing != cpu6502.AbsoluteAddressing {

			break
		}
		vectors = append(vectors, jumpVector{
			address: pc,
			target:  stub.operand,
		})
	}

	return vectors
}
