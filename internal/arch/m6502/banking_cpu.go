package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// readFlowInstruction reads the bytes in one mapper snapshot. Stop before the vectors.
func readFlowInstruction(mem *mapper.Mapper, state mapper.Snapshot, address uint16) (cpu6502.Decoded, bool) {
	var data [cpu6502.MaxOpcodeSize]byte
	code, ok := mem.ReadSnapshot(state, address)
	size := cpu6502.Opcodes[code].Size()
	if !ok || int(address)+size > cpu6502.InterruptVectorStartAddress {
		return cpu6502.Decoded{}, false
	}
	data[0] = code
	for i := 1; i < size; i++ {
		data[i], ok = mem.ReadSnapshot(state, address+uint16(i))
		if !ok {
			return cpu6502.Decoded{}, false
		}
	}

	return cpu6502.Decode(address, data[:size])
}
