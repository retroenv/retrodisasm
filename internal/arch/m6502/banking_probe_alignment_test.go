package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/arch/system/nes/codedatalog"
	"github.com/retroenv/retrogolib/assert"
)

func TestPlausibleCodeRequiresConsistentAlignment(t *testing.T) {
	for _, test := range []struct {
		name  string
		code  []byte
		start uint16
		want  bool
	}{
		{
			name: "backward branch across the entry",
			code: []byte{
				0x8d, 0x21, 7, 0x20, 0xcc, 0x89, 0xad, 0x21, 7,
				0x18, 0x69, 5, 0xc9, 0x32, 0xd0, 0xf0, 0x60,
			},
			start: 0xe104,
		},
		{
			name: "branch into an operand",
			code: []byte{0xd0, 1, 0xa9, 0xea, 0x60},
		},
		{
			name: "jump into an operand",
			code: []byte{0xa9, 0xea, 0x4c, 1, 0xe1},
		},
		{
			name: "branches share a return",
			code: []byte{0xd0, 2, 0xa9, 1, 0x60},
			want: true,
		},
		{
			name: "call can change banks",
			code: []byte{0x20, 0, 0xe2, 0xa9, 0xea, 0x4c, 4, 0xe1},
			want: true,
		},
		{
			name: "mapper store can change banks",
			code: []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 1, 0xe1},
			want: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			mem, ex := probeAlignmentTestExplorer(t, test.code)
			start := test.start
			if start == 0 {
				start = 0xe100
			}

			assert.Equal(t, test.want, ex.plausibleCode(mem.PowerOn(), start))
		})
	}
}

func TestPlausibleCodeKeepsRecordedOverlappingCode(t *testing.T) {
	mem, ex := probeAlignmentTestExplorer(t, []byte{0xd0, 1, 0xa9, 0xea, 0x60})
	ex.hints.CodeDataLog = make([]codedatalog.PrgFlag, 0x10000)
	ex.hints.CodeDataLog[0xe102] = codedatalog.Code
	ex.hints.CodeDataLog[0xe103] = codedatalog.Code
	assert.True(t, ex.plausibleCode(mem.PowerOn(), 0xe100))
}

func probeAlignmentTestExplorer(t *testing.T, code []byte) (*mapper.Mapper, *mappingExplorer) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], code)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)

	return mem, newMappingExplorer(mem, mapper.ExplorationHints{}, false)
}
