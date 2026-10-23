package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestFallbackEntriesKeepCompleteInstructionPaths(t *testing.T) {
	for _, kind := range []string{"speculative", "retained"} {
		t.Run(kind, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
				CHR: make([]byte, 0x2000),
			}
			code := make([]byte, 0x40)
			code[0] = 0x60
			copy(code[0x10:], []byte{0xa2, 0xff, 0x8e, 0x33, 0x60, 0x60})
			copy(code[0x20:], []byte{0x4c, 0x14, 0x80})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			entries := []uint16{0x8010, 0x8014, 0x8020}
			if kind == "speculative" {
				dis.speculative = entries
			} else {
				dis.retained = entries
			}
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, "stx a:$6033", app.PRG[0].Offsets[0x12].Code)
			assert.Equal(t, []byte{0x8e, 0x33, 0x60}, app.PRG[0].Offsets[0x12].Data)
			assert.Equal(t, "", app.PRG[0].Offsets[0x14].Code)
			assert.True(t, app.PRG[0].Offsets[0x20].IsType(program.DataOffset))
			assert.Equal(t, "", app.PRG[0].Offsets[0x20].Code)
			assert.False(t, dis.branchDestinations.Contains(0x8014))
			assert.Empty(t, dis.protectedOperands)
		})
	}
}
