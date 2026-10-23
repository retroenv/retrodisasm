package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/arch/m6502"
	"github.com/retroenv/retrodisasm/internal/assembler/ca65"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/arch/system/nes/parameter"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/log"
)

func TestResolveEntryUsesViewModes(t *testing.T) {
	// The view state shares the unknown swap mode of the power-on code. The
	// view states after the mode write use swap mode 1, thus a destination
	// at $C000 starts only in swap mode 1.
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 8*0x2000),
	}
	ar := m6502.New(log.NewTestLogger(t), parameter.New(ca65.ParamConfig))
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	written, _ := mem.Write(mem.PowerOn(), 0x8000, 0x46)
	view := mapper.View{
		State: mem.PowerOn(),
		Modes: []mapper.Snapshot{mem.Modes(written)},
	}

	// Swap mode 0 maps the second-last bank at $C000, and in swap mode 1
	// R6 can select it.
	physical := 6 * 0x2000
	assert.Len(t, mem.ResolveROM(view.State, 0xc000, physical), 2)
	states := resolveEntry(mem, view, 0xc000, physical)
	assert.Len(t, states, 1)
	assert.Equal(t, mem.Modes(written), mem.Modes(states[0]))
}
