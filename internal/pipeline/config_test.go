package pipeline

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/app/log"
	"github.com/retroenv/retrogolib/arch"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExecuteWithAnnotations(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "game.ini")
	assert.NoError(t, os.WriteFile(filename, []byte("[vectors]\nreset=Boot\n[comments]\n$8000=Boot annotation\n"+
		"[comments_before]\n$8000=Boot section\\nSecond line\n[blank_lines]\n$8000=2\n"+
		"[symbols]\nSecond=2\nFirst=1\n[symbol_groups]\nOrdered=Second, First"), 0o600))
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := cartridge.New()
			cart.PRG[0] = 0x60
			cart.PRG[0x7ffd] = 0x80
			opts := options.Program{
				Parameters: options.Parameters{Annotations: filename},
				Flags: options.Flags{
					Assembler: format,
					Quiet:     true,
				},
			}
			var output bytes.Buffer
			pipe := New(log.NewTestLogger(t))
			app, err := pipe.ExecuteWithCartridge(t.Context(), cart, opts,
				options.NewDisassembler(format, "nes"), &output, arch.NES)
			assert.NoError(t, err)
			assert.Equal(t, "Boot", app.Handlers.Reset)
			assert.True(t, strings.Contains(output.String(), "Boot:"))
			assert.True(t, strings.Contains(output.String(), "Boot annotation"))
			assert.True(t, strings.Contains(output.String(), "\n\n; Boot section\n; Second line\nBoot:"))
			assert.True(t, strings.Contains(output.String(), "; Ordered\nSecond = $0002\nFirst = $0001"))
		})
	}
}

func TestExecuteWithAnnotationsChecksumFailure(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "wrong-game.ini")
	assert.NoError(t, os.WriteFile(filename, []byte("[rom]\nprg_crc32=00000000"), 0o600))
	opts := options.Program{
		Parameters: options.Parameters{Annotations: filename},
		Flags: options.Flags{
			Assembler: "ca65",
			Quiet:     true,
		},
	}
	var output bytes.Buffer
	pipe := New(log.NewTestLogger(t))
	_, err := pipe.ExecuteWithCartridge(t.Context(), cartridge.New(), opts,
		options.NewDisassembler("ca65", "nes"), &output, arch.NES)
	assert.ErrorContains(t, err, "prg_crc32 mismatch")
	assert.Equal(t, 0, output.Len())
}

const bankAnnotations = `
[vectors]
reset = Boot
[labels]
0:$8000 = LoadValue
0:$8003 = Table
1:$8000 = StoreValue
2:$8001 = Routine
[comments]
1:$8003 = End of the store routine
[comments_before]
0:$8000 = Bank 0 entry
[code]
0:$8000 = $8002
1:$8000 = $8003
3:$C000 = $C008
[data]
0:$8003 = $8004
[words]
0:$8003 = Routine
[symbols]
Window = $8000
[constants]
UnusedPort = $0320
[variables]
Buffer = $0310
[operands]
3:$C000 = Routine
3:$C003 = <Buffer
3:$C005 = Window
`

func TestBankAnnotationOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		t.Run(format, func(t *testing.T) {
			cart := bankAnnotationCartridge()
			app, opts, source, err := runBankedDisassembly(t, cart, format, false, bankAnnotations)
			assert.NoError(t, err)

			// The call to $8001 does not split the instructions of banks 0 and 1.
			assert.Equal(t, "lda #$44", app.PRG[0].Offsets[0].Code)
			assert.Equal(t, []byte{0x8d, 0x00, 0x02}, app.PRG[1].Offsets[0].Data)
			assert.Equal(t, "lda #$22", app.PRG[2].Offsets[1].Code)
			assert.NotContains(t, source, "mapping-dependent")
			assert.NotContains(t, source, "_data_8000")

			assert.Equal(t, "LoadValue", app.PRG[0].Offsets[0].Label)
			assert.Equal(t, "Bank 0 entry", app.PRG[0].Offsets[0].CommentBefore)
			assert.Equal(t, "Table", app.PRG[0].Offsets[3].Label)
			assert.Contains(t, app.PRG[0].Offsets[3].Code, "Routine")
			assert.Equal(t, "StoreValue", app.PRG[1].Offsets[0].Label)
			assert.Contains(t, app.PRG[1].Offsets[3].Comment, "End of the store routine")
			assert.Equal(t, "Routine", app.PRG[2].Offsets[1].Label)
			assert.Equal(t, "Boot_bank3_atc000", app.PRG[3].Offsets[0].Label)

			assert.Contains(t, app.PRG[3].Offsets[0].Code, "Routine")
			assert.Contains(t, app.PRG[3].Offsets[3].Code, "Buffer")
			assert.Contains(t, app.PRG[3].Offsets[5].Code, "Window")
			assert.Equal(t, uint16(0x0310), app.Variables["Buffer"])
			assert.Equal(t, uint16(0x8000), app.Constants["Window"])
			assert.NotContains(t, source, "UnusedPort")
			t.Run("reassembly", func(t *testing.T) {
				verifyBankedOutput(t, format, opts, cart, app)
			})
		})
	}
}

func TestBankAnnotationResetLabel(t *testing.T) {
	// Both banks had the same Reset label. Only bank 0 must keep the specified name.
	cart := axromCartridge()
	app, _, _, err := runBankedDisassembly(t, cart, "ca65", false, "[labels]\n0:$8000=Reset")
	assert.NoError(t, err)
	assert.Equal(t, "Reset", app.PRG[0].Offsets[0].Label)
	assert.Equal(t, "Reset_bank1_at8000", app.PRG[1].Offsets[0].Label)
}

func TestBankAnnotationMMC3ModeChange(t *testing.T) {
	// Only the new mode can change the bank at $C000. The operand must stay
	// the same in both modes so the merge keeps the instruction.
	cart := mmcCartridge(4)
	copy(cart.PRG[0xe000:], []byte{0xad, 0, 0xc0, 0xa9, 0x46, 0x8d, 0, 0x80, 0x60})
	app, _, source, err := runBankedDisassembly(t, cart, "ca65", false, `
[labels]
6:$C000=First
[symbols]
Window=$C000
[operands]
7:$E000=Window
`)
	assert.NoError(t, err)
	assert.Equal(t, uint16(0xc000), app.Constants["Window"])
	assert.Contains(t, app.PRG[7].Offsets[0].Code, "Window")
	assert.NotContains(t, source, "Window_bank")
	assert.NotContains(t, source, "mapping-dependent")
}

func TestBankAnnotationRangeRequiresOneMapping(t *testing.T) {
	// Separate mappings used to validate the two ends of a range. No mapping
	// of this program selects bank 2 in both windows.
	cart := mmcCartridge(4)
	cart.PRG[0xe000] = 0x60
	app, _, _, err := runBankedDisassembly(t, cart, "ca65", false, "[code]\n2:$9FFF=$A000")
	assert.ErrorContains(t, err, "cannot map bank 2")
	assert.Nil(t, app)
}

func TestBankAnnotationsKeepTracedCode(t *testing.T) {
	// A label does not limit the analysis of its bank to the code ranges.
	app, _, _, err := runBankedDisassembly(t, bankAnnotationCartridge(), "ca65", false, "[labels]\n2:$8001 = Routine")
	assert.NoError(t, err)
	assert.Equal(t, "Routine", app.PRG[2].Offsets[1].Label)
	assert.Equal(t, "lda #$22", app.PRG[2].Offsets[1].Code)
}

func TestBankAnnotationsRejectUnmappedBank(t *testing.T) {
	for _, content := range []string{
		"[labels]\n1:$C000 = Wrong",
		"[labels]\n0:$C000 = Wrong",
		"[labels]\n4:$8000 = Wrong",
		"[code]\n0:$BFFE = $C001",
	} {
		app, _, _, err := runBankedDisassembly(t, bankAnnotationCartridge(), "ca65", false, content)
		assert.ErrorContains(t, err, "cannot map bank", content)
		assert.Nil(t, app)
	}

	cart := cartridge.New()
	cart.PRG[0x7ffd] = 0x80
	app, _, _, err := runBankedDisassembly(t, cart, "ca65", false, "[labels]\n0:$8010 = Table")
	assert.NoError(t, err)
	assert.Equal(t, "Table", app.PRG[0].Offsets[0x10].Label)
}

// bankAnnotationCartridge returns an UNROM cartridge with four banks. The fixed
// bank calls $8001, but no code selects a bank. Only bank 2 has an instruction
// at this address.
func bankAnnotationCartridge() *cartridge.Cartridge {
	cart := cartridge.New()
	cart.Mapper = 2
	cart.PRG = make([]byte, 4*0x4000)
	cart.CHR = nil
	copy(cart.PRG, []byte{0xa9, 0x44, 0x60, 0x01, 0x80})            // LDA, RTS, data.
	copy(cart.PRG[0x4000:], []byte{0x8d, 0x00, 0x02, 0x60})         // STA, RTS.
	copy(cart.PRG[2*0x4000:], []byte{0x60, 0xa9, 0x22, 0x60})       // RTS, LDA, RTS.
	copy(cart.PRG[3*0x4000:], []byte{0x20, 0x01, 0x80, 0xa9, 0x10}) // JSR $8001, LDA.
	copy(cart.PRG[3*0x4000+5:], []byte{0xad, 0x00, 0x80, 0x40})     // LDA $8000, RTI.
	copy(cart.PRG[len(cart.PRG)-6:], []byte{8, 0xc0, 0, 0xc0, 8, 0xc0})
	return cart
}
