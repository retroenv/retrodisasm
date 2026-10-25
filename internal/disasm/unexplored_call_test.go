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

func TestUnexploredDirectCallCanEnterUnofficialOpcode(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xe2, 0x60})
	copy(cart.PRG[0xe200:], []byte{0x1a, 0xa9, 2, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.explorationComplete = true
	dis.explored = set.New[uint64]()
	dis.knownExplored = set.New[uint64]()
	assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe100}))
	assert.True(t, dis.mapper.OffsetInfo(0xe200).IsType(program.CodeAsData))
	assert.Equal(t, "lda #$02", dis.mapper.OffsetInfo(0xe201).Code)
}

func TestInferredCallDoesNotTraceErasedROMTail(t *testing.T) {
	for _, kind := range []string{
		"guessed", "target code", "caller code", "target execution", "caller execution", "target exploration", "caller exploration",
	} {
		t.Run(kind, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			for i := 0xe200; i < 0xfffa; i++ {
				cart.PRG[i] = 0xff
			}
			cart.PRG[0xe000] = 0x60
			copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xe2, 0x60})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			dis.explorationComplete = true
			dis.explored = set.New[uint64]()
			dis.knownExplored = set.New[uint64]()
			switch kind {
			case "target code":
				dis.mapper.OffsetInfo(0xe200).CodeHint = program.CodeOffset
			case "caller code":
				dis.mapper.OffsetInfo(0xe100).CodeHint = program.CodeOffset

			case "target execution":
				dis.executed = &executedCode{
					opcodes: set.NewFromSlice([]int{0xe200}),
				}

			case "caller execution":
				dis.executed = &executedCode{
					opcodes: set.NewFromSlice([]int{0xe100}),
				}

			case "target exploration":
				dis.explored.Add(codeKey(0xe200, 0xe200))
				dis.knownExplored.Add(codeKey(0xe200, 0xe200))

			case "caller exploration":
				dis.explored.Add(codeKey(0xe100, 0xe100))
				dis.knownExplored.Add(codeKey(0xe100, 0xe100))
			}

			assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe100}))
			if kind == "caller exploration" {
				// Flow tracing stops at an explored call without a recorded target.
				// The entry guard must still accept the caller evidence.
				validator := dis.arch.(inferredEntryValidator)
				assert.True(t, validator.AllowInferredEntry(0xe200, 0xe100))
				return
			}
			assert.Equal(t, kind != "guessed", dis.mapper.OffsetInfo(0xe200).IsType(program.CodeAsData))
		})
	}
}

func TestUnexploredCallKeepsSequentialOperand(t *testing.T) {
	for _, hinted := range []bool{false, true} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		cart.PRG[0xe000] = 0x60
		copy(cart.PRG[0xe100:], []byte{0x20, 3, 0xe2, 0x60})
		copy(cart.PRG[0xe200:], []byte{0xa9, 1, 0x29, 0x0f, 0x85, 0x0a, 0x60})
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		dis.explorationComplete = true
		dis.explored = set.New[uint64]()
		dis.knownExplored = set.New[uint64]()
		if hinted {
			dis.mapper.OffsetInfo(0xe203).CodeHint = program.CodeOffset
		}
		dis.AddAddressToParse(0xe100, 0xe100, 0, nil, false)
		dis.AddAddressToParse(0xe200, 0xe200, 0, nil, false)
		assert.NoError(t, dis.followExecutionFlow(t.Context()))
		dis.processJumpDestinations()
		if hinted {
			assert.Empty(t, dis.mapper.OffsetInfo(0xe202).Code)
			assert.True(t, dis.mapper.OffsetInfo(0xe203).IsType(program.CodeAsData))
			continue
		}
		owner := dis.mapper.OffsetInfo(0xe202)
		assert.Equal(t, "and #$0F", owner.Code)
		assert.Empty(t, dis.mapper.OffsetInfo(0xe203).Data)
		assert.Equal(t, "jsr "+owner.Label+"+1", dis.mapper.OffsetInfo(0xe100).Code)
	}
}

func TestSpeculativeCallsWaitForOtherSeeds(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xe100:], []byte{0x20, 3, 0xe2, 0x60})
	copy(cart.PRG[0xe200:], []byte{0xa9, 1, 0x29, 0xa4, 0x98, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.explorationComplete = true
	dis.explored = set.New[uint64]()
	dis.knownExplored = set.New[uint64]()
	assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe100, 0xe200}))
	dis.processJumpDestinations()
	assert.Equal(t, "and #$A4", dis.mapper.OffsetInfo(0xe202).Code)
	assert.Equal(t, "tya", dis.mapper.OffsetInfo(0xe204).Code)
	assert.Empty(t, dis.mapper.OffsetInfo(0xe203).Data)
	for _, entry := range dis.unexploredEntries() {
		assert.NotEqual(t, uint16(0xe203), entry.address)
	}
}
