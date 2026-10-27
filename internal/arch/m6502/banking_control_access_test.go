package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGTROMControlReadsChangeTheNextMapping(t *testing.T) {
	for _, test := range []gtromAccessCase{
		{
			name:     "direct control read",
			code:     []byte{0xad, 0, 0x50},
			want:     -1,
			unknownA: true,
		},
		{
			name:     "indexed read after dummy latch read",
			code:     []byte{0xbd, 0xff, 0x7f},
			want:     -1,
			unknownA: true,
		},
		{
			name:     "indirect indexed dummy latch read",
			code:     []byte{0xb1, 0x10},
			want:     -1,
			unknownA: true,
		},
		{
			name:     "indexed indirect latch read",
			code:     []byte{0xa1, 0x0f},
			want:     -1,
			unknownA: true,
		},
		{
			name:         "unknown indexed read",
			code:         []byte{0xbd, 0xff, 0x5f},
			unknownIndex: true,
			want:         -1,
			unknownA:     true,
		},
		{
			name: "ordinary RAM read",
			code: []byte{0xad, 0, 0x60},
		},
		{
			name: "immediate operand",
			code: []byte{0xa9, 0x50},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertGTROMLatchAccess(t, test)
		})
	}
}

func TestGTROMWritesAccountForDummyReads(t *testing.T) {
	for _, test := range []gtromAccessCase{
		{
			name: "store dummy read before RAM",
			code: []byte{0x9d, 0xff, 0x5f},
			want: -1,
		},
		{
			name: "store dummy read before flash",
			code: []byte{0x9d, 0xff, 0x7f},
			want: -1,
		},
		{
			name: "read modify write latch",
			code: []byte{0xee, 0, 0x50},
			want: -1,
		},
		{
			name: "write overrides its dummy read",
			code: []byte{0x9d, 0, 0x50},
			want: 0x8000,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertGTROMLatchAccess(t, test)
		})
	}
}

type gtromAccessCase struct {
	name         string
	code         []byte
	unknownIndex bool
	want         int
	unknownA     bool
}

func assertGTROMLatchAccess(t *testing.T, test gtromAccessCase) {
	t.Helper()
	ex, work, ins := gtromAccessTestWork(t, test.code)
	if test.unknownIndex {
		work.registers.x = knownByte{}
	}
	ex.executeInstruction(work, ins)
	assert.Len(t, ex.pending, 1)
	next := ex.pending[0]
	assert.Equal(t, test.want, ex.mem.Mapping(next.location.state)[4])
	if test.unknownA {
		assert.False(t, next.registers.a.known())
	}
}

func gtromAccessTestWork(t *testing.T, code []byte) (*mappingExplorer, flowWork, flowInstruction) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 111,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, code)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state, handled := mem.Write(mem.PowerOn(), 0x5000, 0)
	assert.True(t, handled)
	ins, known := readFlowInstruction(mem, state, 0x8000)
	assert.True(t, known)
	regs := registers{
		a: fullyKnown(1),
		x: fullyKnown(1),
		y: fullyKnown(1),
	}
	regs.ram.write(0x10, fullyKnown(0xff))
	regs.ram.write(0x11, fullyKnown(0x7f))

	return newMappingExplorer(mem, mapper.ExplorationHints{}, false), flowWork{
		location: flowLocation{
			context: rootContext,
			state:   state,
			pc:      0x8000,
		},
		registers: regs,
	}, ins
}
