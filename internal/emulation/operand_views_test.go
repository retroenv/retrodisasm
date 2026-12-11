package emulation

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestRunKeepsOperandAtAnotherCPUAddress(t *testing.T) {
	cart := newCartridge(0, 0x4000, 0x2000)
	copy(cart.PRG, []byte{0xa9, 0xea, 0x4c, 1, 0xc0})
	copy(cart.PRG[0x3ffa:], []byte{1, 0xc0, 0, 0x80, 1, 0xc0})
	result := runTwoFrames(t, cart)
	assert.Equal(t, []int{0, 1, 2}, result.Code)
	assert.Equal(t, []int{3, 4}, result.Operands)
	assert.Equal(t, []mapper.InstructionLocation{
		executedAt(1, 0x8001),
		executedAt(3, 0x8003),
		executedAt(3, 0xc003),
		executedAt(4, 0x8004),
		executedAt(4, 0xc004),
	}, result.OperandViews)
}

func TestMergeOperandViewsUsesAllExecutedCPUAddresses(t *testing.T) {
	firstOpcode := executedAt(1, 0x8001)
	secondOpcode := executedAt(2, 0x8002)
	dataFirst := executedAt(3, 0x8003)
	dataSecond := executedAt(4, 0x8004)
	firstAlias := executedAt(1, 0xc001)
	secondAlias := executedAt(2, 0xa002)
	result, err := mergeResults([]Result{
		{
			Code:         []int{1},
			Operands:     []int{2, 3},
			Views:        []mapper.InstructionLocation{firstOpcode},
			OperandViews: []mapper.InstructionLocation{firstAlias, secondOpcode, dataFirst, dataFirst},
		},
		{
			Code:         []int{2},
			Operands:     []int{1, 4},
			Views:        []mapper.InstructionLocation{secondOpcode},
			OperandViews: []mapper.InstructionLocation{firstOpcode, secondAlias, dataSecond},
		},
	}, 0)
	assert.NoError(t, err)
	assert.Equal(t, []int{3, 4}, result.Operands)
	assert.Equal(t, []mapper.InstructionLocation{
		firstAlias, secondAlias, dataFirst, dataSecond,
	}, result.OperandViews)
}

func TestOperandViewsUseMappedBytesAcrossWindows(t *testing.T) {
	rec := recorder{
		prg: operandMapper{
			0xa000: 0x6000,
			0xa001: 0x6001,
		},
		executed: newExecuted(),
		rom:      make([]byte, 0x8000),
	}
	rec.recordOperands(0x9fff, 0x1fff, 3)
	assert.Equal(t, []mapper.InstructionLocation{
		executedAt(0x6000, 0xa000),
		executedAt(0x6001, 0xa001),
	}, set.SortedFunc(rec.operandViews, mapper.InstructionLocation.Compare))
}
