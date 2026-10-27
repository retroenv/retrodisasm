package quality

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestExpansionRegisterWarnings(t *testing.T) {
	for _, test := range []struct {
		mapper  uint16
		address uint16
		unused  int
	}{
		{
			mapper:  79,
			address: 0x4100,
		},
		{
			mapper:  79,
			address: 0x5fff,
		},
		{
			mapper:  111,
			address: 0x5000,
		},
		{
			mapper:  111,
			address: 0x5fff,
		},
		{
			mapper:  79,
			address: 0x5000,
			unused:  1,
		},
		{
			mapper:  111,
			address: 0x4fff,
			unused:  1,
		},
		{
			mapper:  111,
			address: 0x4018,
			unused:  1,
		},
		{
			address: 0x5000,
			unused:  1,
		},
	} {
		bank := testBank(code(0x8d, byte(test.address), byte(test.address>>8)))
		report := Analyze(&program.Program{
			PRG:    []*program.PRGBank{bank},
			Mapper: test.mapper,
		})
		assert.Equal(t, test.unused, report.Reasons[UnusedAddress], "mapper %d address %04x", test.mapper, test.address)
	}
}
