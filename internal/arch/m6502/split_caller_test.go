package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCallTableHelperCacheTracksRAMState(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x6c, 0x38, 0x60})
	ar, _ := createMockArch(t, cart.PRG[0x8000:])
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	disabled, _ := mem.Write(mem.PowerOn(), 0xa001, 0)
	enabled, _ := mem.Write(mem.PowerOn(), 0xa001, 0x80)
	for _, state := range []mapper.Snapshot{disabled, enabled, disabled, enabled} {
		current := mem.NewTrace(state)
		ar.mapper = current
		helper := ar.callTableHelper(current, 0xe000)
		assert.Equal(t, state == enabled, helper.valid)
	}
}

func TestDecodeTableInstruction(t *testing.T) {
	for _, code := range [][]byte{
		{0xea},
		{0xa5, 0x12},
		{0xbd, 0, 0xe2},
		{0x6c, 0xff, 0},
	} {
		ins, ok := decodeTableInstruction(code)
		assert.True(t, ok)
		assert.Len(t, code, ins.size)
		for size := range code {
			_, ok = decodeTableInstruction(code[:size])
			assert.False(t, ok)
		}
		_, ok = decodeTableInstruction(append(code, 0))
		assert.False(t, ok)
	}
	_, ok := decodeTableInstruction([]byte{0x1a})
	assert.False(t, ok)
}
