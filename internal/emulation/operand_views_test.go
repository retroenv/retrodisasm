package emulation

import (
	"testing"
	"time"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestRunKeepsOperandAtAnotherCPUAddress(t *testing.T) {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x4000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, []byte{0xa9, 0xea, 0x4c, 1, 0xc0})
	copy(cart.PRG[0x3ffa:], []byte{1, 0xc0, 0, 0x80, 1, 0xc0})
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, []int{0, 1, 2}, result.Code)
	assert.Equal(t, []int{3, 4}, result.Operands)
	assert.Equal(t, []mapper.InstructionLocation{
		{
			ROMOffset: 1,
			Address:   0x8001,
		},
		{
			ROMOffset: 3,
			Address:   0x8003,
		},
		{
			ROMOffset: 3,
			Address:   0xc003,
		},
		{
			ROMOffset: 4,
			Address:   0x8004,
		},
		{
			ROMOffset: 4,
			Address:   0xc004,
		},
	}, result.OperandViews)
}

func TestMergeOperandViewsUsesAllExecutedCPUAddresses(t *testing.T) {
	firstOpcode := mapper.InstructionLocation{
		ROMOffset: 1,
		Address:   0x8001,
	}
	secondOpcode := mapper.InstructionLocation{
		ROMOffset: 2,
		Address:   0x8002,
	}
	dataFirst := mapper.InstructionLocation{
		ROMOffset: 3,
		Address:   0x8003,
	}
	dataSecond := mapper.InstructionLocation{
		ROMOffset: 4,
		Address:   0x8004,
	}
	firstAlias := firstOpcode
	firstAlias.Address = 0xc001
	secondAlias := secondOpcode
	secondAlias.Address = 0xa002
	result := mergeResults([]Result{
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
	})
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
		rom:          make([]byte, 0x8000),
		operands:     set.New[int](),
		operandViews: set.New[mapper.InstructionLocation](),
	}
	rec.recordOperands(0x9fff, 0x1fff, 3)
	assert.Equal(t, []mapper.InstructionLocation{
		{
			ROMOffset: 0x6000,
			Address:   0xa000,
		},
		{
			ROMOffset: 0x6001,
			Address:   0xa001,
		},
	}, set.SortedFunc(rec.operandViews, mapper.InstructionLocation.Compare))
}
