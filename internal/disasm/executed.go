package disasm

import (
	"maps"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/set"
)

// ExecutedCode returns copies of the executed opcode and operand ROM offsets.
// Zero frames means that no execution sample is available.
func (dis *Disasm) ExecutedCode() (opcodes, operands []int, frames uint64) {
	if dis.executed == nil {
		return nil, nil, 0
	}
	return slices.Sorted(maps.Keys(dis.executed.opcodes)),
		slices.Sorted(maps.Keys(dis.executed.operands)), dis.executed.frames
}

// ExecutedViews returns a copy of the executed opcode locations and CPU addresses.
func (dis *Disasm) ExecutedViews() []mapper.InstructionLocation {
	if dis.executed == nil {
		return nil
	}
	return slices.Clone(dis.executed.views)
}

// ExecutedOperandViews returns a copy of the operand locations and CPU addresses.
func (dis *Disasm) ExecutedOperandViews() []mapper.InstructionLocation {
	if dis.executed == nil {
		return nil
	}
	return slices.Clone(dis.executed.operandViews)
}

// HasExecutionHints reports whether emulation or a Code/Data Log supplied
// analysis inputs.
func (dis *Disasm) HasExecutionHints() bool {
	return dis.executed != nil || dis.options.CodeDataLog != nil
}

// IsExecutedOpcode reports whether an emulator executed an instruction at
// the CPU address in the mapped bank. A sample without CPU views uses only
// the physical ROM offset.
func (dis *Disasm) IsExecutedOpcode(address uint16) bool {
	if dis.executed == nil {
		return false
	}
	physical, ok := dis.mapper.Resolve(address)
	if !ok {
		return false
	}
	if len(dis.executed.views) == 0 {
		return dis.executed.opcodes.Contains(physical)
	}
	_, executed := slices.BinarySearchFunc(dis.executed.views, mapper.InstructionLocation{
		ROMOffset: physical,
		Address:   address,
	}, mapper.InstructionLocation.Compare)

	return executed
}

// IsExecutedOperand reports whether the address in the mapped bank is an
// operand byte of an instruction that an emulator executed, but not an
// executed opcode. An executed branch does not prove that its target ran.
func (dis *Disasm) IsExecutedOperand(address uint16) bool {
	if dis.executed == nil {
		return false
	}
	physical, ok := dis.mapper.Resolve(address)
	return ok && dis.executed.operands.Contains(physical)
}

// executedCode holds the instructions that an emulator executed, by ROM
// offset. A byte can be both an operand and an opcode when code overlaps.
// The operands set excludes these executed opcodes.
// Operand views exclude opcodes at the same CPU address only.
type executedCode struct {
	opcodes      set.Set[int]
	operands     set.Set[int] // operand bytes that are no executed opcode
	views        []mapper.InstructionLocation
	operandViews []mapper.InstructionLocation
	frames       uint64
}
