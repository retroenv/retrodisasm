// Command qualityprobe records NES execution samples, measures static output
// against a saved sample, and compares two measurements. Use it to make sure
// that a change to the analysis does not lose sampled code.
//
// A saved sample keeps the measurement independent of later emulator changes.
// Measure the output of two source versions with the same sample file, then
// compare the two reports.
//
// Usage:
//
//	qualityprobe sample [-frames n] [-timeout d] rom.nes sample.json.gz
//	qualityprobe measure sample.json.gz report.json.gz -- [retrodisasm options] rom.nes
//	qualityprobe show [-all] report.json.gz
//	qualityprobe compare [-details n] before.json.gz after.json.gz [before after ...]
//
// The measure command needs the retrodisasm option -o. It does not add
// execution hints. Add -verify to require exact reassembly. The compare
// command exits with status 1 when a pair has a measured regression.
package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/retroenv/retrodisasm/internal/cli"
	"github.com/retroenv/retrodisasm/internal/config"
	"github.com/retroenv/retrodisasm/internal/emulation"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/pipeline"
	"github.com/retroenv/retrodisasm/internal/quality"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
)

var (
	errRegressed = errors.New("measured regression")
	errUsage     = errors.New("usage: qualityprobe sample|measure|show|compare, see the package documentation")
)

// listWriter keeps the first write error, so that callers check it once.
type listWriter struct {
	err error
}

func (b *listWriter) printf(w io.Writer, format string, args ...any) {
	if b.err != nil {
		return
	}
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		b.err = wrapWrite(err)
	}
}

func (b *listWriter) offsets(w io.Writer, name string, offsets []int, limit int) {
	for i, offset := range offsets {
		if i == limit {
			b.printf(w, "  %s: %d more\n", name, len(offsets)-limit)
			return
		}
		b.printf(w, "  %s ROM $%06X\n", name, offset)
	}
}

func (b *listWriter) locations(w io.Writer, name string, locations []mapper.InstructionLocation) {
	for _, location := range locations {
		b.printf(w, "%s ROM $%06X @$%04X\n", name, location.ROMOffset, location.Address)
	}
}

func main() {
	err := run(context.Background(), os.Args[1:], os.Stdout)
	if err == nil {
		return
	}

	_, _ = fmt.Fprintln(os.Stderr, "qualityprobe:", err)
	if errors.Is(err, errRegressed) {
		os.Exit(1)
	}

	os.Exit(2)
}

func run(ctx context.Context, args []string, w io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "sample":
		return runSample(ctx, args[1:], w)
	case "measure":
		return runMeasure(ctx, args[1:], w)
	case "show":
		return runShow(args[1:], w)
	case "compare":
		return runCompare(args[1:], w)
	default:
		return errUsage
	}
}

// runSample runs the emulator and saves the executed locations.
func runSample(ctx context.Context, args []string, w io.Writer) error {
	flags := flag.NewFlagSet("sample", flag.ContinueOnError)
	frames := flags.Uint64("frames", 600, "frames of each input script")
	timeout := flags.Duration("timeout", 10*time.Minute, "timeout of each input script")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("parsing sample options: %w", err)
	}
	if flags.NArg() != 2 {
		return errUsage
	}

	cart, err := loadCartridge(flags.Arg(0))
	if err != nil {
		return err
	}
	result, err := emulation.Run(ctx, cart, emulation.Options{
		Frames:  *frames,
		Timeout: *timeout,
	})
	if err != nil {
		return fmt.Errorf("emulating program: %w", err)
	}

	sample := quality.Sample{
		Frames:       result.Frames,
		Opcodes:      result.Code,
		Operands:     result.Operands,
		Views:        result.Views,
		OperandViews: result.OperandViews,
	}
	if err := writeJSON(flags.Arg(1), sample); err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "sample: %d frames, %d opcodes, %d opcode views, %d operands\n",
		sample.Frames, len(sample.Opcodes), len(sample.Views), len(sample.Operands))

	return wrapWrite(err)
}

// runMeasure disassembles a ROM with the retrodisasm options after "--" and
// measures the output against a saved sample.
func runMeasure(ctx context.Context, args []string, w io.Writer) error {
	if len(args) < 4 || args[2] != "--" {
		return errUsage
	}
	sample, err := readJSON[quality.Sample](args[0])
	if err != nil {
		return err
	}

	os.Args = append([]string{"retrodisasm"}, args[3:]...)
	opts, disasmOptions, err := cli.ParseFlags()
	if err != nil {
		return fmt.Errorf("parsing retrodisasm options: %w", err)
	}
	if opts.Output == "" || opts.Output == options.OutputStdout {
		return errors.New("measure needs the retrodisasm option -o with a file name")
	}
	if opts.QualityFrames != 0 {
		return errors.New("measure uses the saved sample and does not accept -quality-frames")
	}

	output, err := os.Create(opts.Output)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	logger := config.CreateLogger(opts.Debug, opts.Quiet)
	app, err := pipeline.New(logger).Execute(ctx, opts, disasmOptions, output)
	if closeErr := output.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("closing output file: %w", closeErr)
	}

	if err != nil {
		return fmt.Errorf("disassembling: %w", err)
	}

	coverage := quality.Measure(app, sample)
	coverage.Hinted = opts.Emulate != 0 || opts.CodeDataLog != ""
	if err := writeJSON(args[1], coverage); err != nil {
		return err
	}
	return wrapWrite(coverage.Write(w))
}

// runShow writes the summary of a saved report. With -all, it lists every
// missing start, conflict, and output issue.
func runShow(args []string, w io.Writer) error {
	flags := flag.NewFlagSet("show", flag.ContinueOnError)
	all := flags.Bool("all", false, "list all missing starts, conflicts, and output issues")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("parsing show options: %w", err)
	}
	if flags.NArg() != 1 {
		return errUsage
	}
	coverage, err := readJSON[quality.Coverage](flags.Arg(0))
	if err != nil {
		return err
	}
	if err := coverage.Write(w); err != nil {
		return wrapWrite(err)
	}
	if !*all {
		return nil
	}

	var b listWriter
	b.locations(w, "missing view", coverage.MissingViews)
	b.locations(w, "conflict view", coverage.ConflictViews)
	b.locations(w, "raw view", coverage.RawViews)
	for _, issue := range coverage.OutputIssues {
		b.printf(w, "issue ROM $%06X @$%04X executed-view=%t form=%s owner ROM $%06X @$%04X size %d bytes % X\n",
			issue.ROMOffset, issue.Address, issue.ExecutedView, issue.Form,
			issue.OwnerROMOffset, issue.OwnerAddress, issue.OwnerSize, issue.Bytes)
	}

	for _, warning := range coverage.ObservedWarnings {
		b.printf(w, "observed warning ROM $%06X %s\n", warning.ROMOffset, warning.Reason)
	}

	return b.err
}

// runCompare compares report pairs that use the same sample.
func runCompare(args []string, w io.Writer) error {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	details := flags.Int("details", 20, "maximum number of listed locations for each change")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("parsing compare options: %w", err)
	}
	if flags.NArg() == 0 || flags.NArg()%2 != 0 {
		return errUsage
	}

	regressed := false
	for i := 0; i < flags.NArg(); i += 2 {
		change, err := comparePair(flags.Arg(i), flags.Arg(i+1))
		if err != nil {
			return err
		}
		if err := writeComparison(w, flags.Arg(i+1), change, *details); err != nil {
			return err
		}
		regressed = regressed || change.Regressed()
	}

	if regressed {
		return errRegressed
	}
	return nil
}

func comparePair(beforePath, afterPath string) (quality.Comparison, error) {
	before, err := readJSON[quality.Coverage](beforePath)
	if err != nil {
		return quality.Comparison{}, err
	}
	after, err := readJSON[quality.Coverage](afterPath)
	if err != nil {
		return quality.Comparison{}, err
	}
	change, err := quality.Compare(before, after)
	if err != nil {
		return quality.Comparison{}, fmt.Errorf("comparing %s: %w", afterPath, err)
	}
	return change, nil
}

func writeComparison(w io.Writer, name string, change quality.Comparison, details int) error {
	var b listWriter
	b.printf(w, "%s: regressed=%t review=%t\n", name, change.Regressed(), change.NeedsReview())
	b.printf(w, "  sampled: gained %d, lost %d (unmatched %d), added missing %d, conflicts +%d/-%d\n",
		len(change.Gained), len(change.Lost), len(change.LostUnmatchedDecoded), len(change.AddedMissing),
		len(change.AddedConflicts), len(change.RemovedConflicts))
	b.printf(w, "  views: gained %d, lost %d, added missing %d, conflicts +%d/-%d\n",
		len(change.GainedDecodedViews), len(change.LostDecodedViews), len(change.AddedMissingViews),
		len(change.AddedConflictViews), len(change.RemovedConflictViews))
	b.printf(w, "  unsampled: warnings +%d/-%d (observed +%d), starts +%d/-%d, decoded +%d/-%d, "+
		"code views +%d/-%d, raw overlaps +%d/-%d\n",
		len(change.AddedWarnings), len(change.RemovedWarnings), len(change.AddedObservedWarnings),
		len(change.AddedUnobserved), len(change.RemovedUnobserved),
		len(change.GainedUnobservedDecoded), len(change.LostUnobservedDecoded),
		len(change.AddedCodeViews), len(change.RemovedCodeViews),
		len(change.AddedRawOverlaps), len(change.RemovedRawOverlaps))

	b.offsets(w, "lost", change.Lost, details)
	b.offsets(w, "added conflict", change.AddedConflicts, details)
	b.offsets(w, "added missing", change.AddedMissing, details)
	b.offsets(w, "gained", change.Gained, details)
	for i, issue := range change.LossDetails {
		if i == details {
			break
		}
		b.printf(w, "  loss detail ROM $%06X @$%04X form=%s owner ROM $%06X @$%04X size %d bytes % X\n",
			issue.ROMOffset, issue.Address, issue.Form, issue.OwnerROMOffset, issue.OwnerAddress,
			issue.OwnerSize, issue.Bytes)
	}

	for i, warning := range change.AddedObservedWarnings {
		if i == details {
			break
		}
		b.printf(w, "  added observed warning ROM $%06X %s\n", warning.ROMOffset, warning.Reason)
	}

	return b.err
}

func loadCartridge(path string) (*cartridge.Cartridge, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening ROM: %w", err)
	}
	defer func() { _ = file.Close() }()

	cart, err := cartridge.LoadFile(file)
	if err != nil {
		return nil, fmt.Errorf("loading ROM: %w", err)
	}
	return cart, nil
}

func writeJSON(path string, value any) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path, err)
	}
	compressed := gzip.NewWriter(file)
	err = json.NewEncoder(compressed).Encode(value)
	if closeErr := compressed.Close(); err == nil {
		err = closeErr
	}

	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

func readJSON[T any](path string) (T, error) {
	var value T
	file, err := os.Open(path)
	if err != nil {
		return value, fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	compressed, err := gzip.NewReader(file)
	if err != nil {
		return value, fmt.Errorf("reading %s: %w", path, err)
	}
	if err := json.NewDecoder(compressed).Decode(&value); err != nil {
		return value, fmt.Errorf("decoding %s: %w", path, err)
	}
	return value, nil
}

func wrapWrite(err error) error {
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}
