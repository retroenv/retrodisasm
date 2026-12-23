package m6502

import (
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/app/log"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ComplementaryBranchPair represents a detected complementary branch sequence.
type ComplementaryBranchPair struct {
	FirstAddress  uint16
	SecondAddress uint16
	FirstBranch   string
	SecondBranch  string
}

// DetectComplementaryBranchSequence checks if the current branch instruction is followed by
// its complementary branch instruction, which would create an unconditional branch pattern.
// Records the pair for later processing and returns true if detected.
func (ar *Arch6502) DetectComplementaryBranchSequence(address uint16, offsetInfo *offset.DisasmOffset) bool {
	instruction := offsetInfo.Opcode.Instruction()

	// Check if this is a conditional branch instruction
	complementary, isConditionalBranch := cpu6502.ComplementaryBranch(instruction.Name())
	if !isConditionalBranch {
		return false
	}

	// Read the next instruction
	nextAddress := address + uint16(len(offsetInfo.Data))
	nextByte, err := ar.dis.ReadMemory(nextAddress)
	if err != nil {
		return false
	}

	// Check if the next byte is a valid opcode
	nextOpcode := cpu6502.Opcodes[nextByte]
	if nextOpcode.Instruction == nil {
		return false
	}

	// Check if the next instruction is the complementary branch
	if nextOpcode.Instruction.Name != complementary {
		return false
	}

	// We found a complementary branch sequence - record it for post-processing
	ar.logger.Debug("Detected complementary branch sequence",
		log.Hex("first_address", address),
		log.String("first_branch", instruction.Name()),
		log.Hex("second_address", nextAddress),
		log.String("second_branch", nextOpcode.Instruction.Name))

	return true
}

func (ar *Arch6502) preserveUnmappedBranch(address uint16, info *offset.DisasmOffset) bool {
	if info.Opcode.Addressing() != int(cpu6502.RelativeAddressing) || len(info.Data) != 2 {
		return false
	}
	target := cpu6502.RelativeTarget(address+2, info.Data[1])
	if target >= ar.codeBaseAddress && target < ar.LastCodeAddress() && ar.mapper.OffsetInfo(target) != nil {
		return false
	}
	// Relocatable assemblers cannot resolve a relative branch to an absolute
	// address outside the labeled code region. Keep the encoded displacement.
	info.Comment = info.Code
	info.Code = ""
	info.SetType(program.CodeAsData)
	ar.dis.ChangeAddressRangeToCodeAsData(address, info.Data)

	return true
}
