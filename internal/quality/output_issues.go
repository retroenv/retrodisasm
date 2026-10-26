package quality

import (
	"cmp"
	"fmt"
	"io"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

// OutputForm identifies the output at an executed start that is not decoded.
type OutputForm string

const (
	OutputMissingView OutputForm = "no-output-view"
	OutputEmpty       OutputForm = "no-output-record"
	OutputData        OutputForm = "data"
	OutputTable       OutputForm = "table"
	OutputOperand     OutputForm = "instruction-operand"
	OutputRaw         OutputForm = "raw-instruction"
)

// OutputIssue describes raw or missing sampled code in one output view.
// ExecutedView confirms the CPU address. Otherwise, Address is an output
// address only, and is zero when no output view covers the physical byte.
// The output form does not explain why the analysis produced that output.
type OutputIssue struct {
	ROMOffset    int
	Address      uint16
	ExecutedView bool
	Form         OutputForm

	// OwnerSize is zero when no output record covers the location. Bytes
	// contains up to three output bytes from the sampled start, as a copy.
	OwnerROMOffset int
	OwnerAddress   uint16
	OwnerSize      int
	Bytes          []byte
}

func (c Coverage) writeOutputIssues(w io.Writer) error {
	for _, issue := range c.OutputIssues[:min(len(c.OutputIssues), maxExamples)] {
		address := ""
		if issue.ExecutedView {
			address = fmt.Sprintf(" CPU $%04X", issue.Address)
		} else if issue.Form != OutputMissingView {
			address = fmt.Sprintf(" output CPU $%04X", issue.Address)
		}

		owner := ""
		if issue.OwnerSize != 0 {
			owner = fmt.Sprintf("; record ROM $%06X CPU $%04X size %d, bytes %X",
				issue.OwnerROMOffset, issue.OwnerAddress, issue.OwnerSize, issue.Bytes)
		}

		if _, err := fmt.Fprintf(w, "quality:   sample output ROM $%06X%s: %s%s\n",
			issue.ROMOffset, address, issue.Form, owner); err != nil {
			return fmt.Errorf("writing sample output: %w", err)
		}
	}

	return nil
}

type outputIssueKey struct {
	location mapper.InstructionLocation
	executed bool
}

func measureOutputIssues(app *program.Program, coverage *Coverage) {
	requests := requestedOutputIssues(coverage)
	if len(requests) == 0 {
		return
	}
	found := set.New[outputIssueKey]()
	for _, bank := range app.PRG {
		coverage.OutputIssues = appendBankIssues(coverage.OutputIssues, bank, requests, found)
	}

	for key := range requests {
		if !found.Contains(key) {
			coverage.OutputIssues = append(coverage.OutputIssues, OutputIssue{
				ROMOffset:    key.location.ROMOffset,
				Address:      key.location.Address,
				ExecutedView: key.executed,
				Form:         OutputMissingView,
			})
		}
	}

	slices.SortFunc(coverage.OutputIssues, compareOutputIssues)
	coverage.OutputIssues = slices.CompactFunc(coverage.OutputIssues, func(first, second OutputIssue) bool {
		return compareOutputIssues(first, second) == 0
	})
}

func requestedOutputIssues(coverage *Coverage) set.Set[outputIssueKey] {
	requests := set.New[outputIssueKey]()
	viewLocations := set.New[int]()
	for _, loc := range coverage.Sample.Views {
		viewLocations.Add(loc.ROMOffset)
	}

	for _, locations := range [][]mapper.InstructionLocation{coverage.RawViews, coverage.MissingViews} {
		for _, loc := range locations {
			requests.Add(outputIssueKey{
				location: loc,
				executed: true,
			})
		}
	}

	for _, locations := range [][]int{coverage.Raw, coverage.Missing} {
		for _, physical := range locations {
			if !viewLocations.Contains(physical) {
				requests.Add(outputIssueKey{location: mapper.InstructionLocation{ROMOffset: physical}})
			}
		}
	}

	return requests
}

func appendBankIssues(out []OutputIssue, bank *program.PRGBank, requests, found set.Set[outputIssueKey]) []OutputIssue {
	owner := -1
	for index, info := range bank.Offsets {
		if len(info.Data) != 0 {
			owner = index
		} else if owner >= 0 && index-owner >= len(bank.Offsets[owner].Data) {
			owner = -1
		}

		loc := mapper.InstructionLocation{
			ROMOffset: bank.ROMOffset + index,
			Address:   bank.BaseAddress + uint16(index),
		}
		key := outputIssueKey{
			location: loc,
			executed: true,
		}
		if !requests.Contains(key) {
			key.location.Address = 0
			key.executed = false
			if !requests.Contains(key) {
				continue
			}
		}

		found.Add(key)
		out = append(out, describeOutputIssue(bank, index, owner, key.executed))
	}

	return out
}

func describeOutputIssue(bank *program.PRGBank, index, owner int, executed bool) OutputIssue {
	issue := OutputIssue{
		ROMOffset:    bank.ROMOffset + index,
		Address:      bank.BaseAddress + uint16(index),
		ExecutedView: executed,
		Form:         OutputEmpty,
	}
	if owner < 0 {
		return issue
	}
	info := bank.Offsets[owner]
	issue.Form = recordOutputForm(info, index != owner)
	issue.OwnerROMOffset = bank.ROMOffset + owner
	issue.OwnerAddress = bank.BaseAddress + uint16(owner)
	issue.OwnerSize = len(info.Data)
	start := index - owner
	end := min(start+cpu6502.MaxOpcodeSize, len(info.Data), len(bank.Offsets)-owner)
	issue.Bytes = slices.Clone(info.Data[start:end])

	return issue
}

func recordOutputForm(info program.Offset, interior bool) OutputForm {
	switch {
	case info.IsType(program.FunctionReference | program.JumpTable):
		return OutputTable

	case info.IsType(program.CodeOffset | program.CodeAsData):
		if interior {
			return OutputOperand
		}
		return OutputRaw

	default:
		return OutputData
	}
}

func compareOutputIssues(first, second OutputIssue) int {
	if order := cmp.Or(cmp.Compare(first.ROMOffset, second.ROMOffset), cmp.Compare(first.Address, second.Address)); order != 0 {
		return order
	}
	if first.ExecutedView != second.ExecutedView {
		if first.ExecutedView {
			return 1
		}
		return -1
	}

	return cmp.Or(cmp.Compare(first.Form, second.Form), cmp.Compare(first.OwnerROMOffset, second.OwnerROMOffset),
		cmp.Compare(first.OwnerAddress, second.OwnerAddress), cmp.Compare(first.OwnerSize, second.OwnerSize),
		slices.Compare(first.Bytes, second.Bytes))
}

func lossOutputDetails(issues []OutputIssue, change Comparison) []OutputIssue {
	physical := set.NewFromSlice(slices.Concat(change.Lost, change.AddedMissing))
	views := set.NewFromSlice(slices.Concat(change.LostDecodedViews, change.AddedMissingViews))
	var details []OutputIssue
	for _, issue := range issues {
		loc := mapper.InstructionLocation{
			ROMOffset: issue.ROMOffset,
			Address:   issue.Address,
		}
		if physical.Contains(issue.ROMOffset) || issue.ExecutedView && views.Contains(loc) {
			issue.Bytes = slices.Clone(issue.Bytes)
			details = append(details, issue)
		}
	}

	return details
}
