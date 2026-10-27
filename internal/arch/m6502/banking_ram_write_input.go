package m6502

import "github.com/retroenv/retrodisasm/internal/mapper"

// ramWriteIndexSource requests an index before an uncertain store clears RAM.
// A caller can supply an index that excludes its saved values from the write.
func (ins flowInstruction) ramWriteIndexSource(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueSource {
	if isUnofficialInstruction(ins.op.Instruction) || !ins.writesRAM() {
		return noEntry
	}
	index, wrap := ins.indexedSourceRegister(regs)
	if index.known() || index.from == noEntry {
		return noEntry
	}
	if wrap == indexedZeroPage {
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
