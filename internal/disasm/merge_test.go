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
	merger.add(first, viewKey(0, 0x8000))
	merger.add(second, viewKey(1, 0xc000))
	result := merger.result([]byte{0xa9, 0x01, 0x60, 0x60})

	assert.Len(t, result.PRG, 2)
	assert.Equal(t, "lda #$01", result.PRG[0].Offsets[0].Code)
	assert.Equal(t, "Entry", result.PRG[0].Offsets[0].Label)
	assert.Equal(t, "rts", result.PRG[1].Offsets[1].Code)
	assert.Equal(t, "Other", result.PRG[1].Offsets[1].Label)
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
	merger.add(low, viewKey(0, 0x8000))
	merger.add(high, viewKey(0, 0xa000))
	result := merger.result([]byte{0x60, 0xea, 0x60})

	assert.Len(t, result.PRG, 1)
	assert.Equal(t, uint16(0xa000), result.PRG[0].BaseAddress)
	assert.Equal(t, "nop", result.PRG[0].Offsets[1].Code)
	assert.Equal(t, uint16(0x8000), result.PRG[0].Constants["Low"])
}

func TestMergerFillsBankWithoutView(t *testing.T) {
	// A bank that no analysis owns keeps its bytes as data.
	app := mergeProgram(
		mergeBank(0, 0x8000, 0, []byte{0x60}),
		mergeBank(1, 0xc000, 1, []byte{0}),
	)
	setCode(app.PRG[0], 0, "rts", 1)

	merger := newProgramMerger()
	merger.add(app, viewKey(0, 0x8000))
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
