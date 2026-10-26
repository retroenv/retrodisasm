package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestInstructionLocationOrder(t *testing.T) {
	first := InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}
	assert.Equal(t, 0, first.Compare(InstructionLocation{
		ROMOffset: 0,
		Address:   0xa000,
	}))
	assert.True(t, first.Compare(InstructionLocation{
		ROMOffset: 1,
		Address:   0x8000,
	}) < 0)
	assert.True(t, first.Compare(InstructionLocation{
		ROMOffset: 0,
		Address:   0xc000,
	}) < 0)
	assert.True(t, first.Compare(InstructionLocation{
		ROMOffset: 0,
		Address:   0x8000,
	}) > 0)
}
