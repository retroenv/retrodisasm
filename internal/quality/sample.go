package quality

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/set"
)

const measurementVersion = 4

// Sample contains executed opcode and operand locations in PRG ROM.
// CPU addresses are optional.
// Frames is the longest input run. The sample does not describe unexecuted code.
type Sample struct {
	Frames   uint64
	Opcodes  []int
	Operands []int

	// Views records the CPU addresses of executed opcodes when available.
	Views []mapper.InstructionLocation
	// OperandViews records operand bytes with their CPU addresses. Older
	// samples can omit this field. Physical offsets remain separate.
	OperandViews []mapper.InstructionLocation
}

// Coverage separates decoded instructions, traced raw bytes, and missing code.
// Physical offsets and CPU views are counted separately. Lists have no duplicates.
type Coverage struct {
	// Version identifies the measurement rules. Compare requires the current
	// version, and the same PRG ROM, sample, and hint mode.
	Version     int
	PRGChecksum uint32
	ROMSize     int
	Sample      Sample
	// Hinted is true when emulation or a Code/Data Log supplied inputs to the
	// output analysis. Measure does not set this field.
	Hinted bool

	Decoded   []int
	Raw       []int
	Missing   []int
	Conflicts []int
	// RawOverlaps is the subset of Raw that ends at another sampled opcode
	// inside the same instruction. These starts still do not count as decoded.
	RawOverlaps []int

	// Unobserved counts traced starts outside the sample. These can be valid
	// code. UnobservedLocations lists these starts in order. The other two
	// lists separate decoded and raw starts outside the sample.
	Unobserved          int
	UnobservedLocations []int
	UnobservedDecoded   []int
	UnobservedRaw       []int

	// Warnings lists heuristic signals. The list does not prove an error.
	// Execution confirms the starts in ObservedWarnings. The warnings can
	// still identify output problems. UnobservedWarnings has no such proof.
	Warnings           []Warning
	ObservedWarnings   []Warning
	UnobservedWarnings []Warning

	// CodeViews keeps the CPU origin and output form of each traced start.
	// A physical execution sample does not confirm a specific CPU origin.
	CodeViews []CodeView

	// These lists measure CPU addresses when the sample includes Views.
	// A decoded alias at another CPU address cannot cover an executed view.
	DecodedViews []mapper.InstructionLocation
	RawViews     []mapper.InstructionLocation
	MissingViews []mapper.InstructionLocation
	// ConflictViews contains output starts at confirmed operand CPU addresses.
	// An opcode at another CPU alias does not remove this operand evidence.
	ConflictViews []mapper.InstructionLocation

	// OutputIssues describes the output at raw or missing sampled starts.
	// The list has no example limit. Duplicate output records occur once.
	OutputIssues []OutputIssue
}

// DecodedPercent returns decoded coverage of the executed sample only.
func (c Coverage) DecodedPercent() float64 {
	if len(c.Sample.Opcodes) == 0 {
		return 0
	}
	return 100 * float64(len(c.Decoded)) / float64(len(c.Sample.Opcodes))
}

// Write writes sample counts and bounded lists of physical ROM locations.
func (c Coverage) Write(w io.Writer) error {
	mode := "static output"
	if c.Hinted {
		mode = "hinted output"
	}

	if _, err := fmt.Fprintf(w, "quality: sample (%s): %d frames, observed %d instructions, decoded %d (%.2f%%), "+
		"raw %d (overlap %d), missing %d, operand conflicts %d, unobserved traced starts %d\n",
		mode, c.Sample.Frames, len(c.Sample.Opcodes), len(c.Decoded), c.DecodedPercent(),
		len(c.Raw), len(c.RawOverlaps), len(c.Missing), len(c.Conflicts), c.Unobserved); err != nil {
		return fmt.Errorf("writing sample report: %w", err)
	}
	if err := c.writeEvidence(w); err != nil {
		return err
	}
	if err := c.writeViews(w); err != nil {
		return fmt.Errorf("writing output views: %w", err)
	}
	if err := c.writeOperandViews(w); err != nil {
		return err
	}
	for _, group := range []struct {
		name    string
		offsets []int
	}{
		{name: "raw code", offsets: c.Raw},
		{name: "overlapping raw code", offsets: c.RawOverlaps},
		{name: "missing", offsets: c.Missing},
		{name: "operand conflict", offsets: c.Conflicts},
	} {
		for _, physical := range firstExamples(group.offsets) {
			if _, err := fmt.Fprintf(w, "quality:   %s ROM $%06X\n", group.name, physical); err != nil {
				return fmt.Errorf("writing sample location: %w", err)
			}
		}
	}

	return c.writeOutputIssues(w)
}

func (c Coverage) writeEvidence(w io.Writer) error {
	_, err := fmt.Fprintf(w, "quality: evidence: unobserved decoded %d, unobserved raw %d, "+
		"warnings at observed starts %d, warnings at unobserved starts %d\n",
		len(c.UnobservedDecoded), len(c.UnobservedRaw), len(c.ObservedWarnings), len(c.UnobservedWarnings))
	if err != nil {
		return fmt.Errorf("writing sample evidence: %w", err)
	}
	return nil
}

// Measure compares an output with executed locations. A raw instruction does
// not count as decoded. An operand that also executed as an opcode is valid
// overlapping code and is not a conflict.
func Measure(app *program.Program, sample Sample) Coverage {
	sample = normalizeSample(sample)
	coverage := Coverage{
		Version:     measurementVersion,
		Sample:      sample,
		PRGChecksum: app.Checksums.PRG,
	}
	starts, size, views := instructionStarts(app)
	coverage.ROMSize = size
	coverage.CodeViews = views
	measureExecutedViews(&coverage)
	physical := measureStarts(starts, sample.Opcodes, sample.Operands)
	coverage.Decoded = physical.decoded
	coverage.Raw = physical.raw
	coverage.Missing = physical.missing
	coverage.Conflicts = physical.conflicts

	measureUnobserved(&coverage, starts)
	measureWarnings(&coverage, analyzeInstructions(app).Warnings)
	coverage.RawOverlaps = rawOverlapStarts(app, coverage.Raw, sample.Opcodes)
	measureOutputIssues(app, &coverage)

	return coverage
}

type codeKind uint8

const (
	rawStart codeKind = iota
	decodedStart
)

// startMeasure sorts sampled locations by the output start at each location.
type startMeasure[K comparable] struct {
	decoded   []K
	raw       []K
	missing   []K
	conflicts []K
}

// startKind returns decodedStart for a decoded start, otherwise rawStart.
func startKind(decoded bool) codeKind {
	if decoded {
		return decodedStart
	}
	return rawStart
}

// measureStarts compares sampled opcodes and operands with the output
// starts. It keeps the sample order. The same rules apply to physical
// offsets and to CPU views.
func measureStarts[K comparable](starts map[K]codeKind, opcodes, operands []K) startMeasure[K] {
	var result startMeasure[K]
	for _, location := range opcodes {
		kind, found := starts[location]
		switch {
		case !found:
			result.missing = append(result.missing, location)
		case kind == decodedStart:
			result.decoded = append(result.decoded, location)
		default:
			result.raw = append(result.raw, location)
		}
	}

	for _, location := range operands {
		if _, found := starts[location]; found {
			result.conflicts = append(result.conflicts, location)
		}
	}

	return result
}

func measureUnobserved(c *Coverage, starts map[int]codeKind) {
	for physical, kind := range starts {
		if _, found := slices.BinarySearch(c.Sample.Opcodes, physical); found {
			continue
		}
		c.UnobservedLocations = append(c.UnobservedLocations, physical)
		if kind == decodedStart {
			c.UnobservedDecoded = append(c.UnobservedDecoded, physical)
		} else {
			c.UnobservedRaw = append(c.UnobservedRaw, physical)
		}
	}

	slices.Sort(c.UnobservedLocations)
	slices.Sort(c.UnobservedDecoded)
	slices.Sort(c.UnobservedRaw)
	c.Unobserved = len(c.UnobservedLocations)
}

func measureWarnings(c *Coverage, warnings []Warning) {
	c.Warnings = warnings
	for _, warning := range warnings {
		if _, observed := slices.BinarySearch(c.Sample.Opcodes, warning.ROMOffset); observed {
			c.ObservedWarnings = append(c.ObservedWarnings, warning)
		} else {
			c.UnobservedWarnings = append(c.UnobservedWarnings, warning)
		}
	}
}

func instructionStarts(app *program.Program) (map[int]codeKind, int, []CodeView) {
	starts := make(map[int]codeKind)
	views := set.New[CodeView]()
	size := 0
	for _, bank := range app.PRG {
		size = max(size, bank.ROMOffset+len(bank.Offsets))
		for i, info := range bank.Offsets {
			if len(info.Data) == 0 || !info.IsType(tracedCode) {
				continue
			}
			physical := bank.ROMOffset + i
			kind := startKind(decodedBankInstruction(info))
			// A decoded view takes priority over a raw view.
			starts[physical] = max(starts[physical], kind)
			views.Add(CodeView{
				ROMOffset: physical,
				Address:   bank.BaseAddress + uint16(i),
				Decoded:   kind == decodedStart,
			})
		}
	}

	return starts, size, slices.SortedFunc(maps.Keys(views), compareCodeViews)
}

func normalizeSample(sample Sample) Sample {
	sample.Views = sortedInstructionLocations(sample.Views)
	sample.OperandViews = instructionLocationDifference(sample.OperandViews, sample.Views)
	opcodes := slices.Clone(sample.Opcodes)
	for _, view := range sample.Views {
		opcodes = append(opcodes, view.ROMOffset)
	}

	sample.Opcodes = sortedUnique(opcodes)
	operands := slices.Clone(sample.Operands)
	for _, view := range sample.OperandViews {
		operands = append(operands, view.ROMOffset)
	}

	operands = sortedUnique(operands)
	sample.Operands = nil
	for _, physical := range operands {
		if _, opcode := slices.BinarySearch(sample.Opcodes, physical); !opcode {
			sample.Operands = append(sample.Operands, physical)
		}
	}

	return sample
}

func sortedUnique(values []int) []int {
	return sortedSet(values, cmp.Compare[int])
}
