package pipeline

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/log"
)

func TestExecutedCodeEndsInferredTable(t *testing.T) {
	requireNESAssembler(t, assembler.Ca65)
	cart := executedTableCartridge()
	dir := t.TempDir()
	opts := options.Program{}
	opts.Input = filepath.Join(dir, "input.nes")
	opts.Output = filepath.Join(dir, "output.asm")
	opts.Assembler = assembler.Ca65
	opts.Quality = true
	disOpts := options.NewDisassembler(assembler.Ca65, "nes")
	disOpts.EmulateFrames = 2
	var source, rom bytes.Buffer
	var report strings.Builder
	p := New(log.NewTestLogger(t))
	p.report = &report
	app, err := p.ExecuteWithCartridge(t.Context(), cart, opts, disOpts, &source, arch.NES)
	assert.NoError(t, err)
	stub := app.PRG[0].Offsets[0x4104]
	assert.Equal(t, []byte{0x4c, 0x80, 0xc1}, stub.Data)
	assert.True(t, stub.IsType(program.CodeOffset))
	assert.False(t, stub.IsType(program.FunctionReference))
	assert.Contains(t, report.String(), "observed 11 instructions, decoded 11 (100.00%)")
	assert.Contains(t, report.String(), "executed CPU views 11, decoded 11, raw 0, missing 0")
	assert.NoError(t, cart.Save(&rom))
	assert.NoError(t, os.WriteFile(opts.Input, rom.Bytes(), 0o600))
	assert.NoError(t, os.WriteFile(opts.Output, source.Bytes(), 0o600))
	verifyBankedOutput(t, assembler.Ca65, opts, cart, app)
}

func executedTableCartridge() *cartridge.Cartridge {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x8000)
	// RAM starts at zero. Static analysis also follows the other branch.
	copy(cart.PRG[0x4000:], []byte{
		0xa5, 0, 0xd0, 0x3c, 0xa5, 0, 0x18, 0x69, 4, 0x85, 0x10,
		0xa9, 0xc1, 0x85, 0x11, 0x6c, 0x10, 0,
	})
	copy(cart.PRG[0x4040:], []byte{
		0xbd, 0, 0xc1, 0x85, 0x10, 0xbd, 1, 0xc1, 0x85, 0x11, 0x6c, 0x10, 0,
	})
	copy(cart.PRG[0x4100:], []byte{0x80, 0xc1, 0x90, 0xc1, 0x4c, 0x80, 0xc1})
	copy(cart.PRG[0x4180:], []byte{0x4c, 0x80, 0xc1})
	copy(cart.PRG[0x4190:], []byte{0x4c, 0x90, 0xc1})
	copy(cart.PRG[0x7ffa:], []byte{0x80, 0xc1, 0, 0xc0, 0x80, 0xc1})
	return cart
}
