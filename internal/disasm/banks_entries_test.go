package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestMappingRoundKeepsKnownEntries(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{
		Entries:     []uint16{0x9f40},
		Calls:       []uint16{0x8100, 0x8200, 0x8400},
		Speculative: []uint16{0x8200, 0x8400},
	}}
	current := mapper.View{
		Entries:     []uint16{0x8300},
		Calls:       []uint16{0x8100, 0x8200},
		Speculative: []uint16{0x8100, 0x8200, 0x9f40},
	}
	retained := previous.retainEntries(current)
	assert.Equal(t, []uint16{0x8100, 0x9f40}, retained.Retained)
	assert.Equal(t, []uint16{0x8300}, retained.Entries)
	assert.Equal(t, []uint16{0x8100, 0x8200}, retained.Calls)
	assert.Equal(t, current.Speculative, retained.Speculative)
	assert.Equal(t, []uint16{0x8100, 0x8200, 0x9f40}, current.Speculative)
	assert.Equal(t, []uint16{0x9f40}, previous.view.Entries)
	previous.view = retained
	retained = previous.retainEntries(mapper.View{})
	assert.Equal(t, []uint16{0x8100, 0x8300, 0x9f40}, retained.Retained)
	assert.Empty(t, retained.Calls)
	withoutRetained := retained
	withoutRetained.Retained = nil
	assert.False(t, (viewDiscovery{view: retained}).matches(withoutRetained, nil))
}

func TestRetainedEntriesFillGapsWithoutSplittingCode(t *testing.T) {
	cart := &cartridge.Cartridge{
		PRG: make([]byte, 0x8000),
		CHR: make([]byte, 0x2000),
	}
	code := make([]byte, 0x40)
	copy(code, []byte{0xa9, 0xea, 0x60})
	copy(code[0x10:], []byte{0xa9, 0x42, 0x60})
	copy(code[0x20:], []byte{0x4c, 1, 0x80})
	copy(code[0x30:], []byte{0xa9, 0x43, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
	dis.retained = []uint16{0x8001, 0x8010, 0x8020, 0x8030}
	dis.mapper.OffsetInfo(0x8010).SetType(program.DataOffset)
	dis.mapper.OffsetInfo(0x8030).CodeHint = program.DataOffset
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$EA", app.PRG[0].Offsets[0].Code)
	assert.Equal(t, "", app.PRG[0].Offsets[1].Code)
	assert.Equal(t, "lda #$42", app.PRG[0].Offsets[0x10].Code)
	assert.Equal(t, "", app.PRG[0].Offsets[0x30].Code)
	assert.False(t, dis.branchDestinations.Contains(0x8001))
	assert.Empty(t, dis.protectedOperands)
}

func TestMappingRoundKeepsKnownHandlers(t *testing.T) {
	previous := viewDiscovery{view: mapper.View{
		Handlers: []uint16{0xe100, 0xe200},
	}}
	current := mapper.View{
		Handlers: []uint16{0xe100, 0xe300},
	}
	assert.False(t, previous.matches(current, nil))
	retained := previous.retainEntries(current)
	assert.Equal(t, []uint16{0xe100, 0xe200, 0xe300}, retained.Handlers)
	assert.Equal(t, []uint16{0xe100, 0xe300}, current.Handlers)
	assert.Equal(t, []uint16{0xe100, 0xe200}, previous.view.Handlers)
	assert.True(t, (viewDiscovery{view: retained}).matches(retained, nil))
}
