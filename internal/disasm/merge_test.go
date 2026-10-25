package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestMergerTakesCodeFromOwnedViews(t *testing.T) {
	// Each analysis supplies the code of its own view. A label that an
	// analysis sets in another bank is added to the code of that bank.
	first := mergeProgram(
		mergeBank(0, 0x8000, 0, []byte{0xa9, 0x01}),
		mergeBank(1, 0xc000, 2, []byte{0x60, 0x60}),
	)
	setCode(first.PRG[0], 0, "lda #$01", 2)
	first.PRG[0].Offsets[0].Label = "Entry"
	first.PRG[1].Offsets[1].Label = "Other"

	second := mergeProgram(
		mergeBank(0, 0x8000, 0, []byte{0xa9, 0x01}),
		mergeBank(1, 0xc000, 2, []byte{0x60, 0x60}),
	)
	setCode(second.PRG[1], 0, "rts", 1)
	setCode(second.PRG[1], 1, "rts", 1)

	merger := newProgramMerger()
	merger.add(first, viewKey(0, 0x8000), 0, 0)
	merger.add(second, viewKey(1, 0xc000), 0, 0)
	result := merger.result([]byte{0xa9, 0x01, 0x60, 0x60})

	assert.Len(t, result.PRG, 2)
	assert.Equal(t, "lda #$01", result.PRG[0].Offsets[0].Code)
	assert.Equal(t, "Entry", result.PRG[0].Offsets[0].Label)
	assert.Equal(t, "rts", result.PRG[1].Offsets[1].Code)
	assert.Equal(t, "Other", result.PRG[1].Offsets[1].Label)
}

func TestSplitLabelsKeepsOverlappingRecords(t *testing.T) {
	for _, test := range []struct {
		name  string
		data  []byte
		owned int
	}{
		{name: "word pointers", data: []byte{0x25, 0x81, 0x90}, owned: 2},
		{name: "long raw record", data: []byte{0x25, 0x81, 0x90, 0xaa, 0xbb}, owned: 5},
	} {
		t.Run(test.name, func(t *testing.T) {
			bank := mergeBank(0, 0x8000, 0, test.data)
			bank.Offsets[0].Data = test.data[:test.owned]
			if test.owned == 2 {
				bank.Offsets[0].Code = ".word $8125"
				bank.Offsets[0].Type = program.FunctionReference
			}

			bank.Offsets[1].Data = test.data[1:3]
			bank.Offsets[1].Code = ".word $9081"
			bank.Offsets[1].Type = program.FunctionReference
			bank.Offsets[1].Label = "Child"
			for i := 2; i < len(test.data); i++ {
				bank.Offsets[i].Data = nil
			}

			splitLabeledRecords(bank)
			assert.Equal(t, test.data[:1], bank.Offsets[0].Data)
			assert.Equal(t, test.data[1:3], bank.Offsets[1].Data)
			assert.Equal(t, ".word $9081", bank.Offsets[1].Code)
			assert.Empty(t, bank.Offsets[2].Data)
			for i := 3; i < len(test.data); i++ {
				assert.Equal(t, test.data[i:i+1], bank.Offsets[i].Data)
			}
		})
	}
}

func TestMergerKeepsInstructionWithImportedOperandLabels(t *testing.T) {
	data := []byte{0xad, 0, 0x20}
	first := mergeProgram(
		mergeBank(0, 0x8000, 0, data),
		mergeBank(1, 0xc000, 3, []byte{0x60}),
	)
	setCode(first.PRG[0], 0, "lda $2000", 3)
	first.PRG[0].Offsets[0].Label = "Entry"
	second := mergeProgram(
		mergeBank(0, 0x8000, 0, data),
		mergeBank(1, 0xc000, 3, []byte{0x60}),
	)
	second.PRG[0].Offsets[0].Label = "OtherEntry"
	second.PRG[0].Offsets[1].Label = "OperandLow"
	second.PRG[0].Offsets[1].Aliases = []string{"OperandAlias"}
	second.PRG[0].Offsets[2].Label = "OperandHigh"
	setCode(second.PRG[1], 0, "rts", 1)

	merger := newProgramMerger()
	merger.add(first, viewKey(0, 0x8000), 0, 0)
	merger.add(second, viewKey(1, 0xc000), 0, 0)
	result := merger.result([]byte{0xad, 0, 0x20, 0x60})
	bank := result.PRG[0]
	assert.Equal(t, "lda $2000", bank.Offsets[0].Code)
	assert.Equal(t, data, bank.Offsets[0].Data)
	assert.Equal(t, "Entry", bank.Offsets[0].Label)
	assert.Equal(t, []string{"OtherEntry"}, bank.Offsets[0].Aliases)
	assert.Equal(t, uint16(0x8001), bank.Constants["OperandLow"])
	assert.Equal(t, uint16(0x8001), bank.Constants["OperandAlias"])
	assert.Equal(t, uint16(0x8002), bank.Constants["OperandHigh"])
	for _, offset := range bank.Offsets[1:] {
		assert.Empty(t, offset.Label)
		assert.Empty(t, offset.Aliases)
		assert.Empty(t, offset.Data)
	}
}

func TestMergerKeepsImportedDataLabels(t *testing.T) {
	bank := mergeBank(0, 0x8000, 0, []byte{1, 2, 3})
	bank.Offsets[0].Data = []byte{1, 2, 3}
	bank.Offsets[1].Data = nil
	bank.Offsets[2].Data = nil
	applyLabels(bank, []bankLabel{{index: 1, names: []string{"DataByte"}}})
	splitLabeledRecords(bank)
	assert.Equal(t, "DataByte", bank.Offsets[1].Label)
	assert.Equal(t, []byte{2}, bank.Offsets[1].Data)
	assert.Empty(t, bank.Constants)
}

func TestMergerWritesBankAtOriginWithMostCode(t *testing.T) {
	// The bank is written at the origin with the most code. The labels of
	// the view at the other origin become constants.
	low := mergeProgram(mergeBank(0, 0x8000, 0, []byte{0x60, 0xea, 0x60}))
	setCode(low.PRG[0], 0, "rts", 1)
	low.PRG[0].Offsets[0].Label = "Low"

	high := mergeProgram(mergeBank(0, 0x8000, 0, []byte{0x60, 0xea, 0x60}))
	high.PRG = append(high.PRG, mergeBank(0, 0xa000, 0, []byte{0x60, 0xea, 0x60}))
	for i, code := range []string{"rts", "nop", "rts"} {
		setCode(high.PRG[1], i, code, 1)
	}

	merger := newProgramMerger()
	merger.add(low, viewKey(0, 0x8000), 0, 0)
	merger.add(high, viewKey(0, 0xa000), 0, 0)
	result := merger.result([]byte{0x60, 0xea, 0x60})

	assert.Len(t, result.PRG, 1)
	assert.Equal(t, uint16(0xa000), result.PRG[0].BaseAddress)
	assert.Equal(t, "nop", result.PRG[0].Offsets[1].Code)
	assert.Equal(t, uint16(0x8000), result.PRG[0].Constants["Low"])
}

func TestMergerPrefersCodeInKnownBank(t *testing.T) {
	// The view at $A000 has more code, but the exploration reached its code
	// only in guessed banks. The code at $8000 is in a known bank.
	data := []byte{0x60, 0xea, 0x60}
	low := mergeProgram(mergeBank(0, 0x8000, 0, data))
	setCode(low.PRG[0], 0, "rts", 1)

	high := mergeProgram(mergeBank(0, 0xa000, 0, data))
	for i, code := range []string{"rts", "nop", "rts"} {
		setCode(high.PRG[0], i, code, 1)
	}

	merger := newProgramMerger()
	merger.add(low, viewKey(0, 0x8000), 1, 0)
	merger.add(high, viewKey(0, 0xa000), 0, 0)
	result := merger.result(data)

	assert.Len(t, result.PRG, 1)
	assert.Equal(t, uint16(0x8000), result.PRG[0].BaseAddress)
}

func TestMergerPrefersEmulatedOrigin(t *testing.T) {
	// The emulator executed the bank at $8000. The view at $A000 has more
	// code, also in a known bank, but the program does not run it there.
	data := []byte{0x60, 0xea, 0x60}
	low := mergeProgram(mergeBank(0, 0x8000, 0, data))
	setCode(low.PRG[0], 0, "rts", 1)

	high := mergeProgram(mergeBank(0, 0xa000, 0, data))
	for i, code := range []string{"rts", "nop", "rts"} {
		setCode(high.PRG[0], i, code, 1)
	}

	merger := newProgramMerger()
	merger.add(low, viewKey(0, 0x8000), 1, 1)
	merger.add(high, viewKey(0, 0xa000), 3, 0)
	result := merger.result(data)

	assert.Len(t, result.PRG, 1)
	assert.Equal(t, uint16(0x8000), result.PRG[0].BaseAddress)
}

func TestMergerWritesVectorBankAtVectorOrigin(t *testing.T) {
	// A program can also select the bank of the power-on vectors in a
	// switchable window. The bank stays at the origin of the vectors.
	data := []byte{0x60, 0xea, 0x60, 0, 0, 0}
	fixed := mergeProgram(mergeBank(0, 0xfffa, 0, data))
	fixed.PRG[0].HasVectors = true

	low := mergeProgram(mergeBank(0, 0x9ffa, 0, data))
	for i, code := range []string{"rts", "nop", "rts"} {
		setCode(low.PRG[0], i, code, 1)
	}

	merger := newProgramMerger()
	merger.vectors = 0
	merger.add(fixed, viewKey(0, 0xfffa), 0, 0)
	merger.add(low, viewKey(0, 0x9ffa), 3, 0)
	result := merger.result(data)

	assert.Len(t, result.PRG, 1)
	assert.Equal(t, uint16(0xfffa), result.PRG[0].BaseAddress)
}

func TestMergerFillsBankWithoutView(t *testing.T) {
	// A bank that no analysis owns keeps its bytes as data.
	app := mergeProgram(
		mergeBank(0, 0x8000, 0, []byte{0x60}),
		mergeBank(1, 0xc000, 1, []byte{0}),
	)
	setCode(app.PRG[0], 0, "rts", 1)

	merger := newProgramMerger()
	merger.add(app, viewKey(0, 0x8000), 0, 0)
	result := merger.result([]byte{0x60, 0x42})

	assert.Len(t, result.PRG, 2)
	assert.Equal(t, []byte{0x42}, result.PRG[1].Offsets[0].Data)
	assert.True(t, result.PRG[1].Offsets[0].IsType(program.DataOffset))
}

func viewKey(bank int, origin uint16) mapper.ViewKey {
	return mapper.ViewKey{
		Bank:   bank,
		Origin: origin,
	}
}

func mergeProgram(banks ...*program.PRGBank) *program.Program {
	return &program.Program{
		PRG:       banks,
		Constants: map[string]uint16{},
		Variables: map[string]uint16{},
	}
}

func mergeBank(id int, origin uint16, romOffset int, data []byte) *program.PRGBank {
	bank := program.NewPRGBank(len(data))
	bank.ID = id
	bank.BaseAddress = origin
	bank.ROMOffset = romOffset
	for i := range data {
		bank.Offsets[i] = program.Offset{
			Address: origin + uint16(i),
			Data:    data[i : i+1],
			Type:    program.DataOffset,
		}
	}
	return bank
}

// setCode makes the bytes at the index one instruction.
func setCode(bank *program.PRGBank, index int, code string, size int) {
	info := &bank.Offsets[index]
	info.Code = code
	info.Type = program.CodeOffset
	start := info.Data
	info.Data = start[:size:size]
	for i := 1; i < size; i++ {
		info.Data = append(info.Data[:i:i], bank.Offsets[index+i].Data[0])
		bank.Offsets[index+i].Data = nil
	}
}
