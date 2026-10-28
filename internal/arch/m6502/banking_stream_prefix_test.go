package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

var streamPrefixJump = []byte{0xa0, 0, 0xb1, 0x10, 0x85, 0x40, 0xc8, 0xb1, 0x10, 0x85, 0x41, 0x6c, 0x40, 0}

var streamPrefixCases = []struct {
	name      string
	prefix    []byte
	body      []byte
	source    uint16
	bankWrite bool
	want      bool
}{
	{
		name:   "ROM cursor",
		body:   streamPrefixJump,
		source: 0xe400,
		want:   true,
	},
	{
		name:      "bank write before read",
		prefix:    []byte{0xa9, 1, 0x8d, 0, 0xc0},
		body:      streamPrefixJump,
		source:    0x8000,
		bankWrite: true,
		want:      true,
	},
	{
		name:   "RAM source",
		body:   streamPrefixJump,
		source: 0x400,
	},
	{
		name:   "call before read",
		prefix: []byte{0x20, 0, 0xe6},
		body:   streamPrefixJump,
		source: 0xe400,
	},
	{
		name:   "unknown branch",
		prefix: []byte{0xd0, 2, 0xea, 0xea},
		body:   streamPrefixJump,
		source: 0xe400,
	},
	{
		name:   "backward branch",
		prefix: []byte{0xa9, 1, 0xd0, 0xfe},
		body:   streamPrefixJump,
		source: 0xe400,
	},
	{
		name:   "unofficial",
		prefix: []byte{0x1a},
		body:   streamPrefixJump,
		source: 0xe400,
	},
	{
		name:   "return",
		prefix: []byte{0x60},
		body:   streamPrefixJump,
		source: 0xe400,
	},
	{
		name:   "direct jump",
		body:   []byte{0xa0, 0, 0xb1, 0x10, 0x4c, 0, 0xe6},
		source: 0xe400,
	},
}

func TestDispatchPrefixAdmission(t *testing.T) {
	for _, test := range streamPrefixCases {
		t.Run(test.name, func(t *testing.T) {
			cart := counterLoopCartridge([]byte{0x60})
			physical := int(test.source)
			if test.bankWrite {
				cart.Mapper = 71
				physical = 0x4000
			}
			code := append([]byte(nil), test.prefix...)
			copy(cart.PRG[0xe300:], append(code, test.body...))
			copy(cart.PRG[physical:], []byte{0, 0xe6})
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			regs := registers{}
			regs.ram.write(0x10, fullyKnown(byte(test.source)))
			regs.ram.write(0x11, fullyKnown(byte(test.source>>8)))
			regs.ram.write(0x400, fullyKnown(0))
			regs.ram.write(0x401, fullyKnown(0xe6))
			position, ok := ex.dispatchROMCursor(flowLocation{
				state: mem.PowerOn(),
				pc:    0xe300,
			}, regs)
			assert.Equal(t, test.want, ok)
			if test.want {
				assert.Equal(t, physical, position)
			}
		})
	}
}
