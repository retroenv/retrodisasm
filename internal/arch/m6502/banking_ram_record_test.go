package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

var recordPrefixReadWrite = []byte{0xa0, 0, 0xb1, 0x10, 0x91, 0x40}

var recordPrefixCases = []struct {
	name   string
	prefix []byte
	body   []byte
	source uint16
	mapper uint16
	want   bool
}{
	{
		name:   "record",
		body:   recordPrefixReadWrite,
		source: 0xe400,
		want:   true,
	},
	{
		name:   "bank write port still reads ROM",
		body:   recordPrefixReadWrite,
		source: 0xe400,
		mapper: 71,
		want:   true,
	},
	{
		name:   "forward return",
		prefix: []byte{0xa9, 0, 0xc9, 1, 0x90, 1, 0x60},
		body:   recordPrefixReadWrite,
		source: 0xe400,
		want:   true,
	},
	{
		name:   "call before record",
		prefix: []byte{0x20, 0, 0xe6},
		body:   recordPrefixReadWrite,
		source: 0xe400,
	},
	{
		name:   "call between accesses",
		body:   []byte{0xa0, 0, 0xb1, 0x10, 0x20, 0, 0xe6, 0x91, 0x40},
		source: 0xe400,
	},
	{
		name:   "call after record",
		body:   []byte{0xa0, 0, 0xb1, 0x10, 0x91, 0x40, 0x20, 0, 0xe6},
		source: 0xe400,
		want:   true,
	},
	{
		name:   "backward branch before record",
		prefix: []byte{0xa2, 0, 0xca, 0x10, 0xfd},
		body:   recordPrefixReadWrite,
		source: 0xe400,
	},
	{
		name:   "RAM copy",
		body:   recordPrefixReadWrite,
		source: 0x400,
	},
	{
		name:   "direct store",
		body:   []byte{0xa0, 0, 0xb1, 0x10, 0x8d, 0, 5},
		source: 0xe400,
	},
}

func TestRAMRecordRequiresDecoderPrefix(t *testing.T) {
	for _, test := range recordPrefixCases {
		t.Run(test.name, func(t *testing.T) {
			cart := counterLoopCartridge([]byte{0x60})
			if test.mapper != 0 {
				cart.Mapper = test.mapper
			}
			code := append([]byte(nil), test.prefix...)
			code = append(code, test.body...)
			copy(cart.PRG[0xe300:], append(code, 0x60))
			cart.PRG[0xe500] = 0x60
			cart.PRG[0xe600] = 0x60
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			regs := registers{}
			regs.ram.write(0x10, fullyKnown(byte(test.source)))
			regs.ram.write(0x11, fullyKnown(byte(test.source>>8)))
			regs.ram.write(0x40, fullyKnown(0))
			regs.ram.write(0x41, fullyKnown(5))
			regs.ram.write(0x400, fullyKnown(0))
			ex.callFrom(0xe300, returnSite{
				context:   rootContext,
				pc:        0xe500,
				state:     mem.PowerOn(),
				registers: regs,
			})
			assert.NoError(t, ex.explore(t.Context()))
			assert.Equal(t, test.want, ex.preservesRAMRecord(mem.PowerOn(), 0xe300))
		})
	}
}
