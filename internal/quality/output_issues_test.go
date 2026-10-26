package quality

import (
	"io"
	"strings"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestOutputIssuesDescribeOwningRecords(t *testing.T) {
	bank := testBank(code(0xad, 0, 0x20), data(0x60), code(0x60), data(0, 0x80))
	bank.ROMOffset = 0x4000
	bank.Offsets[0].Code = "lda $2000"
	bank.Offsets[4].SetType(program.CodeAsData)
	bank.Offsets[5].Data = []byte{0, 0x80}
	bank.Offsets[5].SetType(program.FunctionReference)
	bank.Offsets[6].Data = nil
	sample := Sample{Opcodes: []int{0x4001, 0x4003, 0x4004, 0x4006, 0x5000}}
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank, bank}}, sample)
	assert.Len(t, coverage.OutputIssues, 5)
	for i, form := range []OutputForm{OutputOperand, OutputData, OutputRaw, OutputTable, OutputMissingView} {
		assert.Equal(t, form, coverage.OutputIssues[i].Form)
		assert.False(t, coverage.OutputIssues[i].ExecutedView)
	}

	operand := coverage.OutputIssues[0]
	assert.Equal(t, 0x4000, operand.OwnerROMOffset)
	assert.Equal(t, uint16(0x8000), operand.OwnerAddress)
	assert.Equal(t, 3, operand.OwnerSize)
	assert.Equal(t, []byte{0, 0x20}, operand.Bytes)
	assert.Equal(t, 0x4005, coverage.OutputIssues[3].OwnerROMOffset)
	assert.Equal(t, []byte{0x80}, coverage.OutputIssues[3].Bytes)
	bank.Offsets[0].Data[1] = 1
	assert.Equal(t, []byte{0, 0x20}, operand.Bytes)
	var out strings.Builder
	assert.NoError(t, coverage.Write(&out))
	assert.Contains(t, out.String(), "sample output ROM $004001 output CPU $8001: instruction-operand")
	assert.Contains(t, out.String(), "record ROM $004000 CPU $8000 size 3, bytes 0020")
}

func TestOutputIssuesRequireTheExecutedView(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	loc := mapper.InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	coverage := Measure(app, Sample{Views: []mapper.InstructionLocation{loc}})
	assert.Len(t, coverage.OutputIssues, 1)
	assert.Equal(t, OutputMissingView, coverage.OutputIssues[0].Form)
	assert.Equal(t, loc.Address, coverage.OutputIssues[0].Address)
	assert.True(t, coverage.OutputIssues[0].ExecutedView)
	alias := *bank
	alias.BaseAddress = loc.Address
	alias.Offsets = append([]program.Offset(nil), bank.Offsets...)
	alias.Offsets[0].SetType(program.CodeAsData)
	app.PRG = append(app.PRG, &alias, &alias)
	coverage = Measure(app, coverage.Sample)
	assert.Len(t, coverage.OutputIssues, 1)
	assert.Equal(t, OutputRaw, coverage.OutputIssues[0].Form)
	alias.Offsets[0].ClearType(program.CodeAsData)
	assert.Empty(t, Measure(app, coverage.Sample).OutputIssues)
}

func TestOutputIssuesKeepPhysicalOnlySamplesSeparate(t *testing.T) {
	bank := testBank(data(0, 0))
	alias := *bank
	alias.BaseAddress = 0xa000
	app := &program.Program{PRG: []*program.PRGBank{bank, &alias}}
	coverage := Measure(app, Sample{
		Opcodes: []int{1, 16},
		Views: []mapper.InstructionLocation{{
			ROMOffset: 0,
			Address:   0xa000,
		}},
	})
	assert.Len(t, coverage.OutputIssues, 4)
	assert.True(t, coverage.OutputIssues[0].ExecutedView)
	assert.Equal(t, uint16(0xa000), coverage.OutputIssues[0].Address)
	assert.False(t, coverage.OutputIssues[1].ExecutedView)
	assert.False(t, coverage.OutputIssues[2].ExecutedView)
	assert.Equal(t, uint16(0x8001), coverage.OutputIssues[1].Address)
	assert.Equal(t, uint16(0xa001), coverage.OutputIssues[2].Address)
	assert.Equal(t, OutputMissingView, coverage.OutputIssues[3].Form)
	assert.False(t, coverage.OutputIssues[3].ExecutedView)
}

func TestOutputIssuesDoNotExtendRecordsAcrossBanks(t *testing.T) {
	bank := program.NewPRGBank(1)
	bank.BaseAddress = 0x8000
	bank.Offsets[0] = program.Offset{
		Data: []byte{0x4c, 0, 0x80},
		Type: program.CodeAsData,
	}
	other := program.NewPRGBank(2)
	other.BaseAddress = 0x8001
	other.ROMOffset = 1
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank, other}}, Sample{Opcodes: []int{0, 1}})
	assert.Len(t, coverage.OutputIssues, 2)
	assert.Equal(t, []byte{0x4c}, coverage.OutputIssues[0].Bytes)
	assert.Equal(t, OutputEmpty, coverage.OutputIssues[1].Form)
	assert.Equal(t, 0, coverage.OutputIssues[1].OwnerSize)
}

func TestOutputIssuesBoundBytesAtTheSampledStart(t *testing.T) {
	bank := program.NewPRGBank(8)
	bank.Offsets[0] = program.Offset{
		Data: []byte{0, 1, 2, 3, 4, 5, 6, 7},
		Type: program.DataOffset,
	}
	coverage := Measure(&program.Program{PRG: []*program.PRGBank{bank}}, Sample{Opcodes: []int{2}})
	assert.Len(t, coverage.OutputIssues, 1)
	assert.Equal(t, 8, coverage.OutputIssues[0].OwnerSize)
	assert.Equal(t, []byte{2, 3, 4}, coverage.OutputIssues[0].Bytes)
}

func TestCompareKeepsOutputEvidenceForEachLoss(t *testing.T) {
	bank := testBank(code(0x60), code(0x60))
	bank.Offsets[0].Code = "rts"
	app := &program.Program{PRG: []*program.PRGBank{bank}}
	before := Measure(app, Sample{Opcodes: []int{0, 1}})
	bank.Offsets[0].Code = ""
	bank.Offsets[0].Type = program.DataOffset
	bank.Offsets[1].Type = program.FunctionReference
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.True(t, change.Regressed())
	assert.Len(t, change.LossDetails, 2)
	assert.Equal(t, OutputData, change.LossDetails[0].Form)
	assert.Equal(t, OutputTable, change.LossDetails[1].Form)
	assert.Empty(t, change.LostDecodedViews)
}

func TestCompareExplainsAViewLossWhenAnAliasStillDecodes(t *testing.T) {
	bank := testBank(code(0x60))
	bank.Offsets[0].Code = "rts"
	alias := *bank
	alias.BaseAddress = 0xa000
	app := &program.Program{PRG: []*program.PRGBank{bank, &alias}}
	before := Measure(app, Sample{Views: []mapper.InstructionLocation{{ROMOffset: 0, Address: 0xa000}}})
	app.PRG = app.PRG[:1]
	after := Measure(app, before.Sample)
	change, err := Compare(before, after)
	assert.NoError(t, err)
	assert.Empty(t, change.Lost)
	assert.Len(t, change.LossDetails, 1)
	assert.True(t, change.LossDetails[0].ExecutedView)
	assert.Equal(t, OutputMissingView, change.LossDetails[0].Form)
	assert.Equal(t, uint16(0xa000), change.LossDetails[0].Address)
	change, err = Compare(after, after)
	assert.NoError(t, err)
	assert.False(t, change.Regressed())
	assert.Empty(t, change.LossDetails)
}

func TestWriteOutputIssuesBoundsExamplesAndReturnsErrors(t *testing.T) {
	coverage := Measure(&program.Program{}, Sample{Opcodes: []int{1, 2}})
	coverage.OutputIssues = append(coverage.OutputIssues, coverage.OutputIssues[0])
	coverage.OutputIssues = append(coverage.OutputIssues, coverage.OutputIssues...)
	for len(coverage.OutputIssues) <= maxExamples {
		coverage.OutputIssues = append(coverage.OutputIssues, coverage.OutputIssues...)
	}

	var out strings.Builder
	assert.NoError(t, coverage.writeOutputIssues(&out))
	assert.Equal(t, maxExamples, strings.Count(out.String(), "sample output ROM"))
	assert.Contains(t, out.String(), "no-output-view")
	assert.ErrorIs(t, coverage.writeOutputIssues(&viewErrorWriter{}), io.ErrClosedPipe)
}
