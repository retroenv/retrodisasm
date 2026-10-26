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

type speculativeSeedTest struct {
	name       string
	annotation bool
	referenced bool
	standalone bool
	outgoing   bool
	label      bool
	table      bool
	alias      bool
}

func TestSequentialCodeReplacesUnreferencedSpeculativeSeed(t *testing.T) {
	for _, test := range []speculativeSeedTest{
		{name: "call continuation"},
		{name: "explicit code", annotation: true},
		{name: "direct branch", referenced: true},
		{name: "standalone seed", standalone: true},
		{name: "outgoing branch", outgoing: true},
		{name: "named location", label: true},
		{
			name:  "old table reference",
			table: true,
		},
		{
			name:  "branch in another CPU window",
			alias: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := speculativeSeedCartridge(test)
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			dis.speculative = []uint16{0xe0f4}
			if test.annotation {
				dis.mapper.OffsetInfo(0xe0f4).CodeHint = program.CodeOffset
			}
			if test.label {
				dis.mapper.OffsetInfo(0xe0f4).Label = "named_seed"
			}
			seed := uint16(0xe0f4)
			if test.referenced {
				seed = 0xe180
			}
			assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{seed}))
			assert.NotEmpty(t, dis.mapper.OffsetInfo(0xe0f4).Code)
			if test.table {
				dis.AddAddressToParse(0xe160, 0xe160, 0xe0f4, nil, true)
			}
			if test.alias {
				assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xc0f4}))
			}

			later := uint16(0xe0f0)
			if test.standalone {
				later = 0xe0f3
			}
			dis.historicalFlow = true
			assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{later}))
			keep := test.annotation || test.referenced || test.standalone || test.outgoing || test.label
			assert.Equal(t, !keep, dis.mapper.OffsetInfo(0xe0f3).Code == "lda #$01")
			assert.Equal(t, keep, dis.mapper.OffsetInfo(0xe0f4).Code != "")
			if !keep {
				assert.Equal(t, "rts", dis.mapper.OffsetInfo(0xe0f5).Code)
				assert.NoError(t, dis.vars.Process(dis.codeBaseAddress))
			}
		})
	}
}

func speculativeSeedCartridge(test speculativeSeedTest) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	if test.alias {
		cart.Mapper = 71
		copy(cart.PRG[0xc0f4:], []byte{0x20, 0x60, 0xe1})
	}

	cart.PRG[0xe000] = 0x60
	cart.PRG[0xe200] = 0x60
	copy(cart.PRG[0xe0f0:], []byte{0x20, 0, 0xe2, 0xa9, 1, 0x60})
	copy(cart.PRG[0xe180:], []byte{0x4c, 0xf4, 0xe0})
	if test.outgoing {
		cart.PRG[0xe0f4] = 0x20
		cart.PRG[0xe0f6] = 0xe1
		cart.PRG[0xe160] = 0x60
	}

	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}

func TestExecutedSpeculativeSeedKeepsOverlap(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x60
	cart.PRG[0xe200] = 0x60
	copy(cart.PRG[0xe0f0:], []byte{0x20, 0, 0xe2, 0xa9, 1, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.speculative = []uint16{0xe0f4}
	dis.executed = &executedCode{opcodes: set.NewFromSlice([]int{0xe0f4})}
	assert.NoError(t, dis.followSpeculativeCode(t.Context(), dis.speculative))
	assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe0f0}))
	assert.NotEmpty(t, dis.mapper.OffsetInfo(0xe0f4).Code)
	assert.True(t, dis.mapper.OffsetInfo(0xe0f3).IsType(program.CodeAsData))
}
