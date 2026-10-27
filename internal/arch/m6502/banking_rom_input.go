package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// derivedInput marks a dependency. It does not establish equal values.
const derivedInput valueSource = 1 << 28

// indexedValueSource keeps a RAM read or the index needed for a ROM read.
// A ROM dependency is not an identity between the loaded value and its index.
func (ins flowInstruction) indexedValueSource(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueSource {
	if source := ins.indexedRAMSource(mem, state, regs); source != noEntry {
		return source
	}
	if mem == nil || ins.operand < prgStartAddress {
		return noEntry
	}
	switch ins.op.Instruction.Name {
	case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
	default:
		return noEntry
	}

	index, _ := ins.indexedSourceRegister(regs)
	source := index.from.inputSource()
	if source < entryA || source >= entryRAM+ramAddressCount {
		return noEntry
	}
	if _, mapped := mem.ReadSnapshot(state, ins.operand); !mapped {
		return noEntry
	}

	return derivedInput | source
}

func (source valueSource) inputSource() valueSource {
	if source&indexedRAMSource != 0 {
		return source.indexSource()
	}
	if source&(derivedInput|unarySource) != 0 {
		return source & sourceFieldMask
	}
	return source
}

// derivedReturnInputs requests inputs before an exit loses the values
// that depend on them. Discarded values do not contribute inputs.
func (regs registers) derivedReturnInputs() valueInputs {
	var inputs valueInputs
	for _, value := range []knownByte{regs.a, regs.x, regs.y, regs.nz, regs.carry} {
		if value.from&derivedInput != 0 {
			inputs.add(value.from)
		}
	}

	for _, value := range regs.ram.values.entries() {
		if value.from&derivedInput != 0 {
			inputs.add(value.from)
		}
	}

	for _, value := range regs.stack.values[:regs.stack.depth] {
		if value.from&derivedInput != 0 {
			inputs.add(value.from)
		}
	}

	return inputs
}
