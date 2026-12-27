package m6502

import (
	"context"
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/analysis/knownbits"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502/analysis"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/arch/system/nes/codedatalog"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreMMC3RequestedCombination(t *testing.T) {
	// R6=2 and R7=3 is absent from the linear seed set. Only writes on the
	// executed path should discover this combination, including after RTS.
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 8*0x2000),
	}
	copy(cart.PRG[7*0x2000:], []byte{
		0x20, 0x10, 0xe0, // jsr $e010
		0x4c, 0, 0xa0, // jmp $a000 in the newly selected R7 bank
	})
	copy(cart.PRG[7*0x2000+0x10:], []byte{
		0xa9, 6, 0x8d, 0, 0x80, 0xa9, 2, 0x8d, 1, 0x80,
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x60,
	})
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xe0, 0, 0})
	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	result, err := ar.ExploreMappings(t.Context(), mem, mapper.ExplorationHints{})
	assert.NoError(t, err)
	found := false
	for _, trace := range result.Traces {
		key := mem.Mapping(trace.State)
		if key[4] == 2*0x2000 && key[5] == 3*0x2000 {
			found = true
			assert.True(t, slices.Contains(trace.Entries, 0xe003))
			assert.True(t, slices.Contains(trace.Entries, 0xe024))
		}
	}
	assert.True(t, found)
}

func TestExploreMMC1SerialWrites(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 1,
		PRG:    make([]byte, 4*0x4000),
	}
	copy(cart.PRG[3*0x4000:], []byte{
		0xa9, 2, 0x8d, 0, 0xe0, 0x4a, 0x8d, 0, 0xe0,
		0x4a, 0x8d, 0, 0xe0, 0x4a, 0x8d, 0, 0xe0,
		0x4a, 0x8d, 0, 0xe0, 0x4c, 0, 0x80,
	})
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xc0, 0, 0})
	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	result, err := ar.ExploreMappings(t.Context(), mem, mapper.ExplorationHints{})
	assert.NoError(t, err)
	// Serial latch states with unchanged windows must not duplicate traces.
	assert.Len(t, result.Traces, 4)
	found := false
	for _, trace := range result.Traces {
		if mem.Mapping(trace.State)[4] == 2*0x4000 {
			found = slices.Contains(trace.Entries, 0xc015)
		}
	}
	assert.True(t, found)
}

func TestExploreCDLRootsKeepKnownRegisters(t *testing.T) {
	// Starting every instruction with unknown registers creates false mapper
	// writes and exhausts the discovery limit. Keep one root per code path.
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe000] = 0x40
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	code := []byte{
		0xa9, 6, 0x8d, 0, 0x80, 0xa9, 2, 0x8d, 1, 0x80,
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x8d, 1, 0x80, 0x40,
	}
	copy(cart.PRG[0xe100:], code)
	flags := make([]codedatalog.PrgFlag, len(cart.PRG))
	for i := range code {
		flags[0xe100+i] = codedatalog.Code
	}
	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	result, err := ar.ExploreMappings(t.Context(), mem, mapper.ExplorationHints{
		CodeDataLog: flags,
	})
	assert.NoError(t, err)
	assert.False(t, result.Limited)
	found := false
	for _, trace := range result.Traces {
		key := mem.Mapping(trace.State)
		if key[4] == 2*0x2000 && key[5] == 3*0x2000 {
			found = slices.Contains(trace.Entries, 0xe114)
		}
	}
	assert.True(t, found)
}

func TestExploreUnknownBankWrite(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 4*0x4000),
	}
	// LDA $00, STA $8000, RTS in the fixed last bank.
	copy(cart.PRG[3*0x4000:], []byte{0xa5, 0, 0x8d, 0, 0x80, 0x60})
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xc0, 0, 0})

	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)

	result, err := ar.ExploreMappings(t.Context(), mem, mapper.ExplorationHints{})
	assert.NoError(t, err)
	assert.Len(t, result.Traces, 4)

	for _, trace := range result.Traces {
		assert.True(t, slices.Contains(trace.Entries, 0xc005))
		assert.True(t, slices.Contains(trace.Stops, 0xc002))
	}
}

func TestExploreMappingsCancellation(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 0x8000),
	}
	cart.PRG[0x7ffd] = 0x80

	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = ar.ExploreMappings(ctx, mem, mapper.ExplorationHints{})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestMappingLimitPreservesStaticContinuations(t *testing.T) {
	// Exhausting discovery must not leave a stop at a write whose successor
	// could not be explored. The ordinary static trace can still follow it.
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 0x8000),
	}

	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)

	ex := &mappingExplorer{
		mem:          mem,
		seen:         make(map[flowLocation]analysis.Registers),
		traces:       make(map[mapper.Mapping]*mappingTrace),
		mappingLimit: 1,
	}
	state := mem.Snapshot()
	ex.trace(state)

	loc := flowLocation{
		state: state,
		pc:    0xc000,
	}
	next := loc
	next.pc += 3

	value, valid := knownbits.NewConstant[uint8](8, 1)
	assert.True(t, valid)
	ex.followWrite(loc, next, analysis.Registers{}, 0x8000, value)

	result := ex.results()
	assert.True(t, result.Limited)
	assert.Len(t, result.Traces, 1)
	assert.Empty(t, result.Traces[0].Stops)
}

func BenchmarkSeedHints(b *testing.B) {
	mem, err := mapper.New(&Arch6502{}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	})
	assert.NoError(b, err)
	ex := mappingExplorer{
		mem: mem,
		hints: mapper.ExplorationHints{
			CodeHint: func(mapper.Mapping, uint16) program.OffsetType {
				return program.DataOffset
			},
		},
	}
	state := mem.Snapshot()
	key := mem.Mapping(state)
	b.ReportAllocs()
	for b.Loop() {
		ex.seedHints(state, key)
	}
}

func TestStopAtUnofficialInstruction(t *testing.T) {
	official := cpu6502.Opcodes[0xea].Instruction
	unofficial := cpu6502.Opcodes[0x02].Instruction
	assert.Equal(t, cpu6502.KilName, unofficial.Name)

	tests := []struct {
		name              string
		ins               *cpu6502.Instruction
		branchDestination bool
		hint              program.OffsetType
		want              bool
	}{
		{name: "official", ins: official, want: false},
		{name: "unofficial", ins: unofficial, want: true},
		{name: "unofficial branch destination", ins: unofficial, branchDestination: true, want: false},
		{name: "unofficial code hint", ins: unofficial, hint: program.CodeOffset, want: false},
		{name: "unofficial data hint", ins: unofficial, hint: program.DataOffset, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stopAtUnofficialInstruction(tt.ins, tt.branchDestination, tt.hint)
			assert.Equal(t, tt.want, got)
		})
	}
}
