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
	sample, err := qualitySample(ctx, dis, cart, opts.QualityFrames)
	if err != nil {
		return err
	}

	if sample.Frames != 0 || opts.QualityFrames != 0 {
		coverage := quality.Measure(app, sample)
		coverage.Hinted = dis.HasExecutionHints()
		report.Coverage = &coverage
	}

	if err := report.Write(p.report); err != nil {
		return fmt.Errorf("report output: %w", err)
	}
	return nil
}

// qualitySample returns the execution sample of the quality report. When
// frames is not zero, a separate emulation run supplies the sample.
// Otherwise, the execution hints of the disassembler supply the sample.
func qualitySample(ctx context.Context, dis *disasm.Disasm, cart *cartridge.Cartridge,
	frames uint64) (quality.Sample, error) {

	if frames == 0 {
		opcodes, operands, executedFrames := dis.ExecutedCode()
		return quality.Sample{
			Frames:       executedFrames,
			Opcodes:      opcodes,
			Operands:     operands,
			Views:        dis.ExecutedViews(),
			OperandViews: dis.ExecutedOperandViews(),
		}, nil
	}

	result, err := emulation.Run(ctx, cart, emulation.Options{
		Frames:  frames,
		Timeout: time.Minute,
	})
	if err != nil {
		return quality.Sample{}, fmt.Errorf("measuring execution coverage: %w", err)
	}
	return executionSample(result), nil
}

// executionSample converts the result of an emulation run to a quality
// sample.
func executionSample(result emulation.Result) quality.Sample {
	return quality.Sample{
		Frames:       result.Frames,
		Opcodes:      result.Code,
		Operands:     result.Operands,
		Views:        result.Views,
		OperandViews: result.OperandViews,
	}
}

func validateQualitySampling(opts options.Program, system arch.System) error {
	if opts.QualityFrames != 0 && (system != arch.NES || opts.Binary) {
		return errors.New("execution quality sampling requires a NES cartridge")
	}
	return nil
}
