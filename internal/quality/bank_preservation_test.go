package quality

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestPreservesDecodedBankAcrossCPUOrigins(t *testing.T) {
	before := decodedTestBank(code(0xa9, 0x42), data(0x60))
	before.ROMOffset = 0x4000
	after := decodedTestBank(code(0xa9, 0x42), code(0x60))
	after.ROMOffset = 0x4000
	after.BaseAddress = 0xa000
	assert.True(t, PreservesDecodedBank(before, after))
	assert.False(t, PreservesDecodedBank(after, before))
	after.ROMOffset++
	assert.False(t, PreservesDecodedBank(before, after))
}

func TestPreservesDecodedBankRejectsChangedOutput(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*program.PRGBank)
	}{
		{
			name: "raw code",
			edit: func(bank *program.PRGBank) { bank.Offsets[0].SetType(program.CodeAsData) },
		},
		{
			name: "missing code",
			edit: func(bank *program.PRGBank) { bank.Offsets[0].Code = "" },
		},
		{
			name: "different operand",
			edit: func(bank *program.PRGBank) { bank.Offsets[0].Data[1]++ },
		},
		{
			name: "different size",
			edit: func(bank *program.PRGBank) { bank.Offsets[0].Data = bank.Offsets[0].Data[:1] },
		},
		{
			name: "different bank size",
			edit: func(bank *program.PRGBank) { bank.Offsets = bank.Offsets[:1] },
		},
		{
			name: "data with text",
			edit: func(bank *program.PRGBank) { bank.Offsets[0].Type = program.DataOffset },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := decodedTestBank(code(0xa9, 0x42))
			after := decodedTestBank(code(0xa9, 0x42))
			test.edit(after)
			assert.False(t, PreservesDecodedBank(before, after))
		})
	}
}

func TestPreservesDecodedBankDoesNotRequireRawStarts(t *testing.T) {
	before := decodedTestBank(code(0x02), code(0x60))
	before.Offsets[0].SetType(program.CodeAsData)
	after := decodedTestBank(data(0x02), code(0x60))
	assert.True(t, PreservesDecodedBank(before, after))
}

func decodedTestBank(items ...testItem) *program.PRGBank {
	bank := testBank(items...)
	for index := range bank.Offsets {
		info := &bank.Offsets[index]
		if info.IsType(program.CodeOffset) && len(info.Data) != 0 {
			info.Code = "instruction"
		}
	}

	return bank
}
