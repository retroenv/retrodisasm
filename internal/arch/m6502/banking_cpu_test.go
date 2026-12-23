package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestFlowInstructionVectorBoundary(t *testing.T) {
	cart := &cartridge.Cartridge{PRG: make([]byte, 0x8000)}
	copy(cart.PRG[0x7ff7:], []byte{0xad, 0xad, 0x80})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ins, ok := readFlowInstruction(mem, mem.Snapshot(), cpu6502.InterruptVectorStartAddress-3)
	assert.True(t, ok)
	assert.Equal(t, uint16(0x80ad), ins.Word())
	_, ok = readFlowInstruction(mem, mem.Snapshot(), cpu6502.InterruptVectorStartAddress-2)
	assert.False(t, ok)
}
