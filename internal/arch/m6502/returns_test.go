package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestReturnStopKeepsOtherReturnPaths(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	caller, _ := mem.Write(mem.PowerOn(), 0xa000, 0)
	switched, _ := mem.Write(caller, 0xa000, 1)
	for _, test := range []struct {
		name  string
		state mapper.Snapshot
	}{
		{name: "same bank", state: caller},
		{name: "unknown bank", state: mem.PowerOn()},
	} {
		t.Run(test.name, func(t *testing.T) {
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			site := returnSite{
				state: caller,
				pc:    0x8003,
			}
			ex.addReturnStop(site, switched)
			assert.Equal(t, []mapper.Stop{{Physical: 0, Address: 0x8000, Windows: 0x10}}, ex.results().Stops)
			ex.addReturnStop(site, test.state)
			assert.Empty(t, ex.results().Stops)
			ex.addReturnStop(site, switched)
			assert.Empty(t, ex.results().Stops)
		})
	}
}

func TestInlineReturnStopAddress(t *testing.T) {
	mem, err := mapper.New(&Arch6502{}, &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(t, err)
	caller, _ := mem.Write(mem.PowerOn(), 0xa000, 0)
	switched, _ := mem.Write(caller, 0xa000, 1)
	for _, size := range []uint16{2, 3} {
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		ex.addReturnStop(returnSite{
			state:      caller,
			pc:         0x8003 + size,
			inlineSize: size,
		}, switched)
		assert.Equal(t, []mapper.Stop{{Physical: 0, Address: 0x8000, Windows: 0x10}}, ex.results().Stops)
	}
}
