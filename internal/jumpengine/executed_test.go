package jumpengine

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/log"
	"github.com/retroenv/retrogolib/set"
)

type executedDisasm struct {
	*mockDisasm

	opcodes set.Set[uint16]
}

func (dis *executedDisasm) IsExecutedOpcode(address uint16) bool {
	return dis.opcodes.Contains(address)
}

func TestTableEntryStopsAtExecutedCode(t *testing.T) {
	for _, address := range []uint16{0, 0x8010, 0x8011} {
		mem := newMockMapper()
		dis := &executedDisasm{
			mockDisasm: newMockDisasm(),
			opcodes:    set.NewFromSlice([]uint16{address}),
		}
		// The JMP bytes also form the valid ROM address $B84C.
		dis.Memory[0x8010] = 0x4c
		dis.Memory[0x8011] = 0xb8
		engine := New(log.NewTestLogger(t), &mockArchitecture{})
		engine.InjectDependencies(Dependencies{
			Disasm: dis,
			Mapper: mem,
		})
		caller := &jumpEngineCaller{}
		found, err := engine.processJumpEngineEntry(0x8010, caller, 0x8000)
		assert.NoError(t, err)
		assert.Equal(t, address == 0, found)
		assert.Equal(t, address != 0, caller.terminated)
		assert.Equal(t, found, mem.OffsetInfo(0x8010).IsType(program.FunctionReference))
		assert.Equal(t, found, mem.OffsetInfo(0x8011).IsType(program.FunctionReference))
	}
}
