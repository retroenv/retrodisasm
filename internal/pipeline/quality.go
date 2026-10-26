package pipeline

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/retroenv/retrodisasm/internal/disasm"
	"github.com/retroenv/retrodisasm/internal/emulation"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrodisasm/internal/quality"
	"github.com/retroenv/retrogolib/arch"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

func (p *Pipeline) writeQualityReport(ctx context.Context, dis *disasm.Disasm, app *program.Program,
	cart *cartridge.Cartridge, opts options.Program) error {

	report := quality.Analyze(app)
	opcodes, operands, frames := dis.ExecutedCode()
	views := dis.ExecutedViews()
	operandViews := dis.ExecutedOperandViews()
	hinted := dis.HasExecutionHints()
	if opts.QualityFrames != 0 {
		sample, err := emulation.Run(ctx, cart, emulation.Options{
			Frames:  opts.QualityFrames,
			Timeout: time.Minute,
		})
		if err != nil {
			return fmt.Errorf("measuring execution coverage: %w", err)
		}
		opcodes = sample.Code
		views = sample.Views
		operands = sample.Operands
		operandViews = sample.OperandViews
		frames = sample.Frames
	}

	if frames != 0 || opts.QualityFrames != 0 {
		coverage := quality.Measure(app, quality.Sample{
			Frames:       frames,
			Opcodes:      opcodes,
			Operands:     operands,
			Views:        views,
			OperandViews: operandViews,
		})
		coverage.Hinted = hinted
		report.Coverage = &coverage
	}

	if err := report.Write(p.report); err != nil {
		return fmt.Errorf("report output: %w", err)
	}
	return nil
}

func validateQualitySampling(opts options.Program, system arch.System) error {
	if opts.QualityFrames != 0 && (system != arch.NES || opts.Binary) {
		return errors.New("execution quality sampling requires a NES cartridge")
	}
	return nil
}
