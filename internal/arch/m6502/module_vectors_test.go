package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestModuleVectorsRespectDataHints(t *testing.T) {
	const dispatcher = 0xe100
	const stub = 0xe103
	const target = 0xe200
	mem := moduleVectorTestMapper(t)
	ar := &Arch6502{
		mapper: mem,
	}
	vector := jumpVector{
		address: stub,
		target:  target,
	}
	state := mem.PowerOn()
	assert.True(t, ar.moduleVectorAllowed(mem, state, dispatcher, vector))
	for _, address := range []uint16{stub, target} {
		info := mem.OffsetInfo(address)
		info.CodeHint = program.DataOffset
		assert.False(t, ar.moduleVectorAllowed(mem, state, dispatcher, vector))
		info.CodeHint = program.UnknownOffset
	}
}

func TestModuleVectorsExcludeInterruptVectorBytes(t *testing.T) {
	mem := moduleVectorTestMapper(t)
	vectors := moduleVectorEntries(mem, mem.PowerOn(), 0xfff7)
	assert.Equal(t, []jumpVector{
		{
			address: 0xfff7,
			target:  0xe200,
		},
	}, vectors)
}

func moduleVectorTestMapper(t *testing.T) *mapper.Mapper {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe200] = 0x60
	copy(cart.PRG[0xfff7:], []byte{0x4c, 0, 0xe2, 0x4c, 0, 0xe2, 0x4c, 0, 0xe2})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)

	return mem
}
