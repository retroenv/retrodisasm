package m6502

import (
	"context"
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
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
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	combination := func(key mapper.Mapping) bool {
		return key[4] == 2*0x2000 && key[5] == 3*0x2000
	}
	assert.True(t, markedEntry(mem, ex, combination, 0xe003))
	assert.True(t, markedEntry(mem, ex, combination, 0xe024))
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
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	// Serial latch states with unchanged windows must not duplicate traces.
	// Only the power-on mapping and the selected bank 2 are reachable.
	assert.Len(t, ex.traces, 2)
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x4000), 0xc015))

	// Only the fifth serial write changes a window.
	stops := make(map[uint16]uint8)
	for _, stop := range ex.results().Stops {
		stops[stop.Address] |= stop.Windows
	}
	assert.Equal(t, uint8(0x30), stops[0xc012])
	for _, address := range []uint16{0xc002, 0xc006, 0xc00a, 0xc00e} {
		_, ok := stops[address]
		assert.False(t, ok, "serial write without a window change")
	}
}

func TestExploreSharedJumpTarget(t *testing.T) {
	// Two functions jump to the same routine in another window. The routine
	// is analyzed once, and its return continues after both calls.
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 8*0x2000),
	}
	fixed := 7 * 0x2000
	copy(cart.PRG[fixed:], []byte{
		0xa9, 0x06, 0x8d, 0x00, 0x80, // select swap mode 0
		0x20, 0x10, 0xe0, // jsr $e010
		0x20, 0x20, 0xe0, // jsr $e020
		0x4c, 0x0b, 0xe0, // jmp $e00b
	})
	copy(cart.PRG[fixed+0x10:], []byte{0xa9, 1, 0x4c, 0x00, 0xc1}) // lda #1, jmp $c100
	copy(cart.PRG[fixed+0x20:], []byte{0xa9, 2, 0x4c, 0x00, 0xc1}) // lda #2, jmp $c100
	cart.PRG[6*0x2000+0x100] = 0x60                                // rts in the fixed bank at $C000
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xe0, 0, 0})

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.Len(t, ex.functions[0xc100], 1)
	anyMapping := func(mapper.Mapping) bool {
		return true
	}
	assert.True(t, markedEntry(mem, ex, anyMapping, 0xe008))
	assert.True(t, markedEntry(mem, ex, anyMapping, 0xe00b))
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
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{
		CodeDataLog: flags,
	})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[4] == 2*0x2000 && key[5] == 3*0x2000
	}, 0xe114))
}

func TestExploreUnknownBankWrite(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 2,
		PRG:    make([]byte, 4*0x4000),
	}
	// LDA $00, STA $8000, RTS in the fixed last bank.
	copy(cart.PRG[3*0x4000:], []byte{0xa5, 0, 0x8d, 0, 0x80, 0x60})
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xc0, 0, 0})

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	// An unknown value keeps the bank register unknown. The write must not
	// enumerate the banks, and the continuation must remain an entry.
	assert.Len(t, ex.traces, 1)
	assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
		return true
	}, 0xc005))

	// The write does not change a window, so the static analysis continues.
	result := ex.results()
	assert.Len(t, result.Views, 1)
	assert.True(t, slices.Contains(result.Views[0].Entries, 0xc005))
	assert.Empty(t, result.Stops)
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

func TestPhysicalOffset(t *testing.T) {
	key := mapper.Mapping{-1, -1, -1, -1, 0x4000, 0x6000, -1, -1}

	assert.Equal(t, 0x4000, physicalOffset(key, 0x8000))
	assert.Equal(t, 0x6010, physicalOffset(key, 0xa010))
	assert.Equal(t, -1, physicalOffset(key, 0xc000))
	assert.Equal(t, -1, physicalOffset(key, 0x0000))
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

// mmc3TestCart returns an MMC3 cartridge with 8 banks of 8 KiB. The code
// starts the fixed last bank at $E000, which is the reset handler.
func mmc3TestCart(code []byte) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 8*0x2000),
	}
	copy(cart.PRG[7*0x2000:], code)
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xe0, 0, 0})
	return cart
}

func exploreTestCart(t *testing.T, cart *cartridge.Cartridge,
	hints mapper.ExplorationHints) (*mapper.Mapper, *mappingExplorer) {

	t.Helper()

	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	ex, err := ar.explore(t.Context(), mem, hints)
	assert.NoError(t, err)
	assert.False(t, ex.limited)
	return mem, ex
}

// markedEntry reports whether the exploration marked the address as an entry
// in a state with a mapping that matches.
func markedEntry(mem *mapper.Mapper, ex *mappingExplorer, matches func(mapper.Mapping) bool, entry uint16) bool {
	for mark := range ex.marks {
		if mark.pc == entry && matches(mem.Mapping(mark.state)) {
			return true
		}
	}
	return false
}

// lowerBank returns a matcher for the mappings with the ROM offset at $8000.
func lowerBank(romOffset int) func(mapper.Mapping) bool {
	return func(key mapper.Mapping) bool {
		return key[4] == romOffset
	}
}

func TestExploreSharesFixedBankFunction(t *testing.T) {
	// A fixed-bank function that does not use the bank registers is analyzed
	// once for all callers. Each return continues in the bank of its caller.
	code := make([]byte, 0, 4*13+1)
	for bank := range byte(4) {
		code = append(code, 0xa9, 6, 0x8d, 0, 0x80, 0xa9, bank, 0x8d, 1, 0x80, 0x20, 0, 0xe1)
	}
	code = append(code, 0x40) // rti
	cart := mmc3TestCart(code)
	copy(cart.PRG[7*0x2000+0x100:], []byte{0xa2, 1, 0x60}) // ldx #1, rts

	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	start := mem.PowerOn()
	ex.trace(start)
	ex.seedVectors(start, cpu6502.ResetAddress)
	assert.NoError(t, ex.explore(t.Context()))

	assert.Len(t, ex.functions[0xe100], 1)
	for bank := range 4 {
		assert.True(t, markedEntry(mem, ex, lowerBank(bank*0x2000), 0xe00d+uint16(13*bank)))
	}
}

func TestExploreInheritedBankValue(t *testing.T) {
	// The function writes the bank number of its caller. The callers supply
	// the value, so each call selects its own bank.
	cart := mmc3TestCart([]byte{
		0xa9, 2, 0x20, 0, 0xe1, // lda #2, jsr $e100
		0xa9, 3, 0x20, 0, 0xe1, // lda #3, jsr $e100
		0x40, // rti
	})
	copy(cart.PRG[7*0x2000+0x100:], []byte{
		0xa2, 6, 0x8e, 0, 0x80, // ldx #6, stx $8000
		0x8d, 1, 0x80, 0x60, // sta $8001, rts
	})

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x2000), 0xe005))
	assert.True(t, markedEntry(mem, ex, lowerBank(3*0x2000), 0xe00a))
}

func TestExplorePartialBankSelect(t *testing.T) {
	// The bank select value has unknown CHR mode bits and known target bits.
	cart := mmc3TestCart([]byte{
		0xa5, 0, 0x29, 0x80, 0x09, 6, 0x8d, 0, 0x80, // lda $00, and #$80, ora #6, sta $8000
		0xa9, 5, 0x8d, 1, 0x80, 0x40, // lda #5, sta $8001, rti
	})

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(5*0x2000), 0xe00e))
}

func TestExploreUnknownBankSkipsData(t *testing.T) {
	// The program jumps to $8000 without a known bank. Only banks that hold
	// plausible code at the address are explored, not zero-filled data.
	cart := mmc3TestCart([]byte{
		0xa9, 0, 0x8d, 0, 0x80, // lda #0, sta $8000: target R0, swap mode 0
		0x4c, 0, 0x80, // jmp $8000
	})
	copy(cart.PRG[2*0x2000:], []byte{0xa9, 1, 0x60}) // lda #1, rts

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x2000), 0x8000))
	for _, bank := range []int{0, 1, 3, 4, 5} {
		assert.False(t, markedEntry(mem, ex, lowerBank(bank*0x2000), 0x8000))
	}

	// Each guessed bank is a view with speculative entries.
	result := ex.results()
	assert.True(t, slices.ContainsFunc(result.Views, func(view mapper.View) bool {
		return view.Bank == 2 && view.Origin == 0x8000 && slices.Contains(view.Speculative, 0x8000)
	}))
}

func TestExploreUnknownBankSkipsKIL(t *testing.T) {
	// The opcode metadata does not flag KIL as unofficial. A bank that starts
	// with KIL at the jump target holds data, not code.
	cart := mmc3TestCart([]byte{
		0xa9, 0, 0x8d, 0, 0x80, // lda #0, sta $8000: target R0, swap mode 0
		0x4c, 0, 0x80, // jmp $8000
	})
	copy(cart.PRG[2*0x2000:], []byte{0xa9, 1, 0x60}) // lda #1, rts
	copy(cart.PRG[3*0x2000:], []byte{0x02, 0x60})    // kil, rts

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x2000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(3*0x2000), 0x8000))
}

func TestExploreUnknownCallerBankDoesNotBecomeKnown(t *testing.T) {
	cart := mmc3TestCart([]byte{
		0xa9, 6, 0x8d, 0, 0x80, // Select the swap mode, but not the bank.
		0x20, 0, 0x80, 0x40,
	})
	copy(cart.PRG[2*0x2000:], []byte{0xa9, 1, 0x60})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	found := false
	for _, view := range ex.results().Views {
		if view.Bank == 2 && view.Origin == 0x8000 {
			found = true
			assert.NotEmpty(t, view.Code)
			assert.Equal(t, 0, view.Known)
		}
	}
	assert.True(t, found)
}

func TestExploreKnownBankDoesNotInventOtherBanks(t *testing.T) {
	cart := mmc3TestCart([]byte{
		0xa9, 6, 0x8d, 0, 0x80,
		0xa9, 2, 0x8d, 1, 0x80,
		0x20, 0, 0x80, 0x40,
	})
	copy(cart.PRG[2*0x2000:], []byte{0xa9, 1, 0x60})
	// These bytes decode as code, but no bank write selects them.
	copy(cart.PRG[3*0x2000:], []byte{0xa9, 2, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x2000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(3*0x2000), 0x8000))
}

func TestExploreGuessedBankModeWrite(t *testing.T) {
	// The program selects swap mode 1 and branches to $DFF0 with an unknown
	// R6 bank. The guessed bank 2 holds code that selects swap mode 0, but the
	// code can be data, so swap mode 0 is no mode of the program.
	cart := mmc3TestCart([]byte{
		0xa9, 0x46, 0x8d, 0, 0x80, // lda #$46, sta $8000: target R6, swap mode 1
		0xa9, 0, 0xf0, 0xe7, // lda #0, beq $dff0
	})
	copy(cart.PRG[2*0x2000+0x1ff0:], []byte{0xa9, 6, 0x8d, 0, 0x80, 0x60}) // lda #6, sta $8000, rts

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[6] == 2*0x2000
	}, 0xdff0))
	assert.Len(t, ex.modes, 1)
	written, _ := mem.Write(mem.PowerOn(), 0x8000, 0x46)
	assert.Equal(t, mem.Modes(written), ex.modes[0])
}
