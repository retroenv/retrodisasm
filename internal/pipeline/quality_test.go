package pipeline

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/emulation"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/log"
)

func TestQualityExecutionSample(t *testing.T) {
	for _, name := range []string{"independent", "hinted", "cdl"} {
		t.Run(name, func(t *testing.T) {
			// The emulator starts RAM at zero. Static analysis keeps it unknown.
			cart := nromTestCartridge([]byte{0xa5, 0, 0x85, 0x10, 0xa9, 0x81, 0x85, 0x11, 0x6c, 0x10, 0},
				[]byte{0, 0x80, 0, 0x80, 0, 0x80})
			copy(cart.PRG[0x100:], []byte{0xe8, 0x4c, 0, 0x81})
			opts := options.Program{}
			opts.Assembler = assembler.Ca65
			opts.Output = filepath.Join(t.TempDir(), "output.asm")
			opts.Quality = true
			disOpts := options.NewDisassembler(assembler.Ca65, "nes")
			if name == "hinted" {
				disOpts.EmulateFrames = 2
			} else {
				opts.QualityFrames = 2
			}
			if name == "cdl" {
				flags := make([]byte, len(cart.PRG))
				flags[0x100] = 1
				disOpts.CodeDataLog = io.NopCloser(bytes.NewReader(flags))
			}
			var source, report strings.Builder
			p := New(log.NewTestLogger(t))
			p.report = &report
			app, err := p.ExecuteWithCartridge(t.Context(), cart, opts, disOpts, &source, arch.NES)
			assert.NoError(t, err)
			assert.Contains(t, report.String(), "observed 7 instructions")
			assert.Contains(t, report.String(), "executed CPU views 7")
			assert.Contains(t, report.String(), "executed operand CPU views 8, conflicting code starts 0")
			if name != "independent" {
				assert.Contains(t, report.String(), "hinted output")
				assert.Contains(t, report.String(), "decoded 7 (100.00%)")
				assert.Contains(t, report.String(), "executed CPU views 7, decoded 7, raw 0, missing 0")
				assert.Equal(t, "inx", app.PRG[0].Offsets[0x100].Code)
			} else {
				assert.Contains(t, report.String(), "static output")
				assert.Contains(t, report.String(), "missing 2")
				assert.Contains(t, report.String(), "executed CPU views 7, decoded 5, raw 0, missing 2")
				assert.Equal(t, "", app.PRG[0].Offsets[0x100].Code)
			}
		})
	}
}

func TestQualitySamplingRequiresNESCartridge(t *testing.T) {
	opts := options.Program{}
	opts.QualityFrames = 1
	p := New(log.NewTestLogger(t))
	_, err := p.ExecuteWithCartridge(t.Context(), cartridge.New(), opts, options.Disassembler{},
		&strings.Builder{}, arch.CHIP8System)
	assert.ErrorContains(t, err, "requires a NES cartridge")
	opts.Binary = true
	_, err = p.ExecuteWithCartridge(t.Context(), cartridge.New(), opts, options.Disassembler{},
		&strings.Builder{}, arch.NES)
	assert.ErrorContains(t, err, "requires a NES cartridge")
}

func TestProtectedOperandBranchRoundTrip(t *testing.T) {
	for _, format := range []string{assembler.Ca65, assembler.Asm6} {
		t.Run(format, func(t *testing.T) {
			requireNESAssembler(t, format)
			// RAM starts at zero. BNE runs but does not reach LDA's operand.
			cart := nromTestCartridge([]byte{0xa5, 0, 0xd0, 1, 0xa9, 0x60, 0x4c, 6, 0x80},
				[]byte{6, 0x80, 0, 0x80, 6, 0x80})
			dir := t.TempDir()
			opts := options.Program{}
			opts.Input = filepath.Join(dir, "input.nes")
			opts.Output = filepath.Join(dir, "output.asm")
			opts.Assembler = format
			disOpts := options.NewDisassembler(format, "nes")
			disOpts.EmulateFrames = 2
			var source, rom bytes.Buffer
			app, err := New(log.NewTestLogger(t)).ExecuteWithCartridge(t.Context(), cart, opts,
				disOpts, &source, arch.NES)
			assert.NoError(t, err)
			assert.Equal(t, "lda #$60", app.PRG[0].Offsets[4].Code)
			assert.NoError(t, cart.Save(&rom))
			assert.NoError(t, os.WriteFile(opts.Input, rom.Bytes(), 0o600))
			assert.NoError(t, os.WriteFile(opts.Output, source.Bytes(), 0o600))
			verifyBankedOutput(t, format, opts, cart, app)
		})
	}
}

func TestExecutionSampleKeepsAllLocations(t *testing.T) {
	result := emulation.Result{
		Code:     []int{1},
		Operands: []int{2},
		Frames:   3,
		Views: []mapper.InstructionLocation{
			{
				ROMOffset: 1,
				Address:   0x8001,
			},
		},
		OperandViews: []mapper.InstructionLocation{
			{
				ROMOffset: 2,
				Address:   0x8002,
			},
		},
	}
	sample := executionSample(result)
	assert.Equal(t, result.Frames, sample.Frames)
	assert.Equal(t, result.Code, sample.Opcodes)
	assert.Equal(t, result.Operands, sample.Operands)
	assert.Equal(t, result.Views, sample.Views)
	assert.Equal(t, result.OperandViews, sample.OperandViews)
}

// nromTestCartridge returns a 32 KiB NROM cartridge with code at $8000.
// The vectors are the NMI, reset, and IRQ addresses at $FFFA.
func nromTestCartridge(code, vectors []byte) *cartridge.Cartridge {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x8000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, code)
	copy(cart.PRG[len(cart.PRG)-len(vectors):], vectors)
	return cart
}
