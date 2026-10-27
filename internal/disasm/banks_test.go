package disasm

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/arch/system/nes/codedatalog"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

// Mapper numbers of the banked test cartridges.
const (
	uxromMapper uint16 = 2
	mmc3Mapper  uint16 = 4
	mmc2Mapper  uint16 = 9
	gtromMapper uint16 = 111
)

func TestMappingTraceStopsAtUnofficial(t *testing.T) {
	// Mapping continuations must not resume code after an unofficial opcode.
	// Direct branches and explicit code hints must still permit that opcode.
	for _, test := range []struct {
		name       string
		prefix     []byte
		annotation bool
		wantCode   bool
	}{
		{
			name: "fallthrough",
		},
		{
			name:     "direct branch",
			prefix:   []byte{0x4c, 3, 0xc0},
			wantCode: true,
		},
		{
			name:     "conditional branch",
			prefix:   []byte{0xd0, 2, 0xea, 0xea},
			wantCode: true,
		},
		{
			name:       "code hint",
			annotation: true,
			wantCode:   true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 2,
				PRG:    make([]byte, 0x10000),
			}
			code := append(bytes.Clone(test.prefix), 0x04, 0, 0xa9, 1, 0x8d, 0, 0x80, 0xa9, 0x42, 0x60)
			copy(cart.PRG[0xc000:], code)
			copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
			opts := options.NewDisassembler(assembler.Ca65, "nes")
			opts.StopAtUnofficial = true
			dis := testProgram(t, opts, cart, nil)
			if test.annotation {
				assert.NoError(t, dis.ApplyAnnotations(writeConfig(t, "[code]\n$C000=$C001")))
			}
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			continuation := app.PRG[3].Offsets[len(test.prefix)+7]
			assert.Equal(t, test.wantCode, continuation.IsType(program.CodeOffset))
		})
	}
}

func TestMappingCallReturnsToSelectedBank(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	// The function in fixed ROM selects bank 1 before it returns to $8003.
	copy(cart.PRG, []byte{0x20, 0, 0xe1, 0x20, 0x10, 0x80, 0x60})
	copy(cart.PRG[0x2003:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xe100:], []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x60})
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := newNESTestProgram(t, cart)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$42", app.PRG[1].Offsets[3].Code)
	assert.False(t, app.PRG[0].Offsets[3].IsType(program.CodeOffset|program.CodeAsData))
	assert.False(t, app.PRG[0].Offsets[0x10].IsType(program.CodeOffset|program.CodeAsData))
}

func TestMappingFixedCodeCallsSelectedBank(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	// The return stays in fixed ROM, but its next call uses the new bank.
	copy(cart.PRG, []byte{0x4c, 0, 0xe1})
	copy(cart.PRG[0x2010:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xe2, 0x20, 0x10, 0x80, 0x60})
	copy(cart.PRG[0xe200:], []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x60})
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := newNESTestProgram(t, cart)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$42", app.PRG[1].Offsets[0x10].Code)
	assert.False(t, app.PRG[0].Offsets[0x10].IsType(program.CodeOffset|program.CodeAsData))
}

func TestMappingHintsDiscoverMMC3Mode(t *testing.T) {
	// Code outside the vector paths must discover the same bank switch as a
	// vector entry. Operands must not become independent exploration roots.
	for _, source := range []string{"vector", "annotation", "annotation after return", "cdl"} {
		t.Run(source, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 4,
				PRG:    make([]byte, 0x10000),
			}
			cart.PRG[0xe000] = 0x40
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			entry := 0xe100
			if source == "annotation after return" {
				cart.PRG[entry] = 0x60
				entry++
			}
			copy(cart.PRG[entry:], []byte{0xa9, 0x46, 0x8d, 0, 0x80, 0x4c, 0, 0xc1})
			copy(cart.PRG[0x100:], []byte{0xa9, 0x42, 0x60})
			opts := options.NewDisassembler(assembler.Ca65, "nes")
			switch source {
			case "vector":
				copy(cart.PRG[0xfffc:], []byte{0, 0xe1})

			case "cdl":
				flags := make([]byte, len(cart.PRG))
				for i := range 8 {
					flags[entry+i] = byte(codedatalog.Code)
				}
				opts.CodeDataLog = io.NopCloser(bytes.NewReader(flags))
			}
			dis := testProgram(t, opts, cart, nil)
			if source == "annotation" || source == "annotation after return" {
				config := fmt.Sprintf("[code]\n$E100=$%04X", entry+7)
				assert.NoError(t, dis.ApplyAnnotations(writeConfig(t, config)))
			}
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			target := app.PRG[0].Offsets[0x100]
			assert.True(t, target.IsType(program.CodeOffset|program.CodeAsData))
			assert.Equal(t, byte(0xa9), target.Data[0])
		})
	}
}

func TestMappingTraceRetainsRAMStoreContinuation(t *testing.T) {
	// The same indexed store can write RAM or a mapper register. A mapping
	// stop from one path must not remove the other path's continuation.
	for _, stopAtUnofficial := range []bool{false, true} {
		t.Run(strconv.FormatBool(stopAtUnofficial), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 4,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe000:], []byte{
				0xa9, 0x46, 0xa2, 0,
				0x24, 0, 0xd0, 2, 0xa2, 1,
				0x9d, 0xff, 0x7f, 0x4c, 0, 0x80,
			})
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			copy(cart.PRG, []byte{0xa9, 0x42, 0x60})
			opts := options.NewDisassembler(assembler.Ca65, "nes")
			opts.StopAtUnofficial = stopAtUnofficial
			dis := testProgram(t, opts, cart, nil)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			// The store at $E00A writes RAM if X is 0. The jump after it
			// is code. The bank select value sets swap mode 1, so that the
			// jump target is the fixed bank in the mode of the program.
			fixed := app.PRG[len(app.PRG)-1]
			assert.Equal(t, "jmp a:$8000", fixed.Offsets[0x0d].Code)
			assert.True(t, fixed.Offsets[0x0d].IsType(program.CodeOffset))
		})
	}
}

func TestTraceInstructionAcrossUNROMBoundary(t *testing.T) {
	// Splitting a physical output record must not stop CPU execution at the
	// bank boundary or treat the operand in the next bank as an opcode.
	cart := cartridge.New()
	cart.Mapper = 2
	cart.PRG = make([]byte, 3*0x4000)
	cart.PRG[0x3fff] = 0xa9
	copy(cart.PRG[0x8000:], []byte{0x42, 0xa9, 0x37, 0x60})
	copy(cart.PRG[len(cart.PRG)-4:], []byte{0xff, 0xbf, 0, 0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.True(t, app.PRG[0].Offsets[0x3fff].IsType(program.CodeAsData))
	assert.Equal(t, []byte{0xa9}, app.PRG[0].Offsets[0x3fff].Data)
	assert.Equal(t, "lda #$37", app.PRG[2].Offsets[1].Code)
	assert.Equal(t, "rts", app.PRG[2].Offsets[3].Code)
}

func TestRewriteBankSymbols(t *testing.T) {
	names := map[string]string{"Entry": "Entry_bank1", "ABCD": "ABCD_bank1"}
	assert.Equal(t, "lda Entry_bank1+1,X", rewriteSymbols("lda Entry+1,X", names))
	assert.Equal(t, ".word $ABCD, ABCD_bank1", rewriteSymbols(".word $ABCD, ABCD", names))
	assert.Equal(t, "EntryExtra", rewriteSymbols("EntryExtra", names))
}

func TestEmulationHintsWithoutBanking(t *testing.T) {
	// A program without bank switching uses the code that the emulator
	// executes. The high byte is computed, so literal callback inference
	// cannot follow this jump through RAM.
	code := []byte{
		0xa9, 0x10, // $8000: lda #$10
		0x85, 0x00, // $8002: sta $00
		0xa9, 0x7f, // $8004: lda #$7F
		0x18,    // $8006: clc
		0x69, 1, // $8007: adc #$01
		0x85, 0x01, // $8009: sta $01
		0x6c, 0x00, 0x00, // $800B: jmp ($0000)
		0, 0,
		0xe8,             // $8010: inx
		0x4c, 0x10, 0x80, // $8011: jmp $8010
	}
	for _, frames := range []uint64{0, 2} {
		t.Run(strconv.FormatUint(frames, 10), func(t *testing.T) {
			cart := newNROMCartridge()
			opts := options.NewDisassembler(assembler.Ca65, "nes")
			opts.EmulateFrames = frames
			dis := testProgram(t, opts, cart, code)

			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, frames > 0, app.PRG[0].Offsets[0x10].IsType(program.CodeOffset))
		})
	}
}

func TestEmulationHintKeepsJumpEngineContext(t *testing.T) {
	// An emulated start at the jump of a jump engine must not start a new
	// function. The analysis follows the start after the static code, so
	// that the jump engine finds its caller and the function table. A start
	// in the function table does not change the table entry.
	code := []byte{
		0x20, 0x05, 0x80, // $8000: jsr $8005
		0x1a, 0x80, // $8003: .word $801a
		0x0a,       // $8005: asl a
		0xa8,       // $8006: tay
		0x68,       // $8007: pla
		0x85, 0x04, // $8008: sta $04
		0x68,       // $800A: pla
		0x85, 0x05, // $800B: sta $05
		0xc8,       // $800D: iny
		0xb1, 0x04, // $800E: lda ($04),Y
		0x85, 0x06, // $8010: sta $06
		0xc8,       // $8012: iny
		0xb1, 0x04, // $8013: lda ($04),Y
		0x85, 0x07, // $8015: sta $07
		0x6c, 0x06, 0x00, // $8017: jmp ($0006)
		0x40, // $801A: rti
	}
	cart := newNROMCartridge()
	opts := options.NewDisassembler(assembler.Ca65, "nes")
	dis := testProgram(t, opts, cart, code)
	dis.emulated = []uint16{0x8003, 0x8017}

	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.True(t, app.PRG[0].Offsets[0x1a].IsType(program.CodeOffset))
	assert.True(t, app.PRG[0].Offsets[3].IsType(program.FunctionReference))
}

func TestSpeculativeCodeKeepsEarlierInstructions(t *testing.T) {
	for _, branch := range [][]byte{{0x4c, 1, 0x80}, {0x20, 1, 0x80, 0x60}, {0xd0, 0xef, 0x60}} {
		cart := newNROMCartridge()
		code := make([]byte, 0x30)
		copy(code, []byte{0xa9, 0xea, 0x60})
		copy(code[0x10:], branch)
		copy(code[0x20:], []byte{0xa9, 0x42, 0x60})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
		dis.speculative = []uint16{0x8001, 0x8010, 0x8020}
		dis.speculativeCalls = set.NewFromSlice([]uint16{0x8001, 0x8020})
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, "lda #$EA", app.PRG[0].Offsets[0].Code)
		assert.Equal(t, "", app.PRG[0].Offsets[1].Code)
		assert.Equal(t, "lda #$42", app.PRG[0].Offsets[0x20].Code)
		assert.Equal(t, "_func_8020", app.PRG[0].Offsets[0x20].Label)
		assert.False(t, dis.branchDestinations.Contains(0x8001))
		assert.Empty(t, dis.protectedOperands)
	}
}

func TestViewDiscoveryTracksSpeculativeEntries(t *testing.T) {
	view := mapper.View{
		Speculative: []uint16{0x8010},
	}
	discovery := viewDiscovery{
		view: view,
	}
	assert.True(t, discovery.matches(view, nil))
	view.Speculative = []uint16{0x8011}
	assert.False(t, discovery.matches(view, nil))
}

func TestLateCodeEntryRevisitsIndexedData(t *testing.T) {
	for _, emulated := range []bool{false, true} {
		cart := newNROMCartridge()
		code := []byte{0xbd, 3, 0x80, 0xea, 0x60}
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
		if emulated {
			dis.emulated = []uint16{0x8003}
		} else {
			dis.speculative = []uint16{0x8003}
			dis.speculativeCalls = set.NewFromSlice([]uint16{0x8003})
		}
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, "nop", app.PRG[0].Offsets[3].Code)
		assert.Equal(t, "rts", app.PRG[0].Offsets[4].Code)
	}
}

func TestExecutedFallthroughOverridesDataReference(t *testing.T) {
	for _, configuredData := range []bool{false, true} {
		cart := newNROMCartridge()
		code := []byte{0xbd, 3, 0x80, 0xea, 0x60}
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
		dis.executed = &executedCode{
			opcodes: set.NewFromSlice([]int{0, 3, 4}),
		}
		if configuredData {
			assert.NoError(t, dis.ApplyAnnotations(writeConfig(t, "[data]\n$8003=$8003")))
		}
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, !configuredData, app.PRG[0].Offsets[3].Code == "nop")
	}
}

func TestExploredFallthroughOverridesDataReference(t *testing.T) {
	for _, mapperID := range []uint16{2, 30} {
		for _, configuredData := range []bool{false, true} {
			t.Run(fmt.Sprintf("mapper%d/data%t", mapperID, configuredData), func(t *testing.T) {
				cart := newBankedCartridge(mapperID)
				// The indexed read marks the next instruction as data before
				// the parser reaches it. Mapping exploration reaches both.
				copy(cart.PRG[0xc000:], []byte{0xbd, 3, 0xc0, 0xea, 0x60})
				copy(cart.PRG[0xfffc:], []byte{0, 0xc0})
				dis := newNESTestProgram(t, cart)
				if configuredData {
					assert.NoError(t, dis.ApplyAnnotations(writeConfig(t, "[data]\n$C003=$C003")))
				}
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				assert.Equal(t, !configuredData, app.PRG[3].Offsets[3].Code == "nop")
				assert.Equal(t, !configuredData, app.PRG[3].Offsets[4].Code == "rts")
			})
		}
	}
}

// newBankedCartridge returns a cartridge with 64 KiB PRG ROM for the mapper.
func newBankedCartridge(mapperID uint16) *cartridge.Cartridge {
	return &cartridge.Cartridge{
		Mapper: mapperID,
		PRG:    make([]byte, 0x10000),
	}
}

// newNROMCartridge returns a cartridge with 32 KiB PRG ROM and 8 KiB CHR ROM
// and no mapper.
func newNROMCartridge() *cartridge.Cartridge {
	return &cartridge.Cartridge{
		PRG: make([]byte, 0x8000),
		CHR: make([]byte, 0x2000),
	}
}

// setEmptyExploration marks the mapping exploration as complete with no
// decoded instructions.
func setEmptyExploration(dis *Disasm) {
	dis.explorationComplete = true
	dis.explored = set.New[uint64]()
	dis.knownExplored = set.New[uint64]()
}

// newTestViewAnalysis returns the analysis of the view in an exploration
// that contains the views.
func newTestViewAnalysis(t *testing.T, dis *Disasm, view mapper.View, views ...mapper.View) *Disasm {
	t.Helper()

	index := newExplorationIndex(mapper.Exploration{
		Views: views,
	})
	next, err := dis.newViewAnalysis(t.Context(), view, index, nil)
	assert.NoError(t, err)

	return next
}
