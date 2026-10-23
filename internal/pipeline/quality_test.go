package pipeline

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/log"
)

func TestQualityExecutionSample(t *testing.T) {
	for _, name := range []string{"independent", "hinted", "cdl"} {
		t.Run(name, func(t *testing.T) {
			cart := cartridge.New()
			cart.PRG = make([]byte, 0x8000)
			cart.CHR = make([]byte, 0x2000)
			// The emulator starts RAM at zero. Static analysis keeps it unknown.
			copy(cart.PRG, []byte{0xa5, 0, 0x85, 0x10, 0xa9, 0x81, 0x85, 0x11, 0x6c, 0x10, 0})
			copy(cart.PRG[0x100:], []byte{0xe8, 0x4c, 0, 0x81})
			copy(cart.PRG[0x7ffa:], []byte{0, 0x80, 0, 0x80, 0, 0x80})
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
			if name != "independent" {
				assert.Contains(t, report.String(), "hinted output")
				assert.Contains(t, report.String(), "decoded 7 (100.00%)")
				assert.Equal(t, "inx", app.PRG[0].Offsets[0x100].Code)
			} else {
				assert.Contains(t, report.String(), "static output")
				assert.Contains(t, report.String(), "missing 2")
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
