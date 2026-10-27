package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ramWriteIndexSource requests an index before an uncertain store clears RAM.
// A caller can supply an index that excludes its saved values from the write.
func (ins flowInstruction) ramWriteIndexSource(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueSource {
	if isUnofficialInstruction(ins.op.Instruction) || !ins.writesRAM() {
		return noEntry
	}
	var index knownByte
	zeroPage := false
	switch ins.op.Addressing {
	case cpu6502.ZeroPageXAddressing:
		index = regs.x
		zeroPage = true

	case cpu6502.ZeroPageYAddressing:
		index = regs.y
		zeroPage = true

	case cpu6502.AbsoluteXAddressing:
		index = regs.x

	case cpu6502.AbsoluteYAddressing:
		index = regs.y

	default:
		return noEntry
	}

	if index.known() || index.from == noEntry {
		return noEntry
	}
	if zeroPage {
		return index.from
	}
	for value := range uint16(256) {
		if byte(value)&index.mask != index.value {
			continue
		}
		_, access := memoryRAM(mem, state, ins.operand+value)
		if access&(mapper.RAMWrite|mapper.RAMUnknown) != 0 {
			return index.from
		}
	}

	return noEntry
}
