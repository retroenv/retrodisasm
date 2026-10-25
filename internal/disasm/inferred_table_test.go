package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestSpeculativeTableEntryDoesNotTraceErasedROM(t *testing.T) {
	for _, kind := range []string{
		"guessed", "official", "unofficial", "short tail", "configured", "executed", "explored", "known table",
	} {
		t.Run(kind, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			cart.PRG[0xe000] = 0x60
			copy(cart.PRG[0xe100:], []byte{0, 0xe2})
			for i := 0xe200; i < 0xfffa; i++ {
				cart.PRG[i] = 0xff
			}
			if kind == "official" {
				copy(cart.PRG[0xe200:], []byte{0xa9, 1, 0x60})
			}
			if kind == "unofficial" {
				copy(cart.PRG[0xe200:], []byte{0x1a, 0xa9, 1, 0x60})
			}
			if kind == "short tail" {
				cart.PRG[0xe203] = 0x60
			}

			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			dis.explorationComplete = true
			dis.explored = set.New[uint64]()
			dis.knownExplored = set.New[uint64]()
			dis.mapper.OffsetInfo(0xe100).SetType(program.FunctionReference)
			dis.speculativeFlow = true
			switch kind {
			case "configured":
				dis.mapper.OffsetInfo(0xe200).CodeHint = program.CodeOffset

			case "executed":
				dis.executed = &executedCode{
					opcodes: set.NewFromSlice([]int{0xe200}),
				}

			case "explored":
				dis.explored.Add(codeKey(0xe200, 0xe200))
				dis.knownExplored.Add(codeKey(0xe200, 0xe200))

			case "known table":
				dis.speculativeFlow = false
			}

			dis.AddAddressToParse(0xe200, 0xe200, 0xe100, nil, true)
			assert.NoError(t, dis.followExecutionFlow(t.Context()))
			info := dis.mapper.OffsetInfo(0xe200)
			parsed := info.Code != "" || info.IsType(program.CodeAsData)
			assert.Equal(t, kind != "guessed", parsed)
			if kind == "guessed" {
				assert.Empty(t, info.BranchFrom)
				assert.False(t, dis.IsBranchDestination(0xe200))
			}
		})
	}
}
