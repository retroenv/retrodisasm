package quality

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// rawOverlapStarts requires two sampled opcodes and a split output record.
// It does not infer adjacent CPU bytes across an 8 KiB mapping window.
func rawOverlapStarts(app *program.Program, raw, observed []int) []int {
	if len(raw) == 0 {
		return nil
	}
	var overlaps []int
	for _, bank := range app.PRG {
		for i, info := range bank.Offsets {
			physical := bank.ROMOffset + i
			if _, found := slices.BinarySearch(raw, physical); !found || !splitInstruction(bank, i, info) {
				continue
			}
			if _, found := slices.BinarySearch(observed, physical+len(info.Data)); found {
				overlaps = append(overlaps, physical)
			}
		}
	}

	return sortedUnique(overlaps)
}

func splitInstruction(bank *program.PRGBank, index int, info program.Offset) bool {
	if len(info.Data) == 0 || !info.IsType(program.CodeAsData) {
		return false
	}
	opcode := cpu6502.Opcodes[info.Data[0]]
	if opcode.Instruction == nil || len(info.Data) >= opcodeSize(opcode) {
		return false
	}
	next := index + len(info.Data)
	if next >= len(bank.Offsets) ||
		(bank.BaseAddress+uint16(index))>>13 != (bank.BaseAddress+uint16(next))>>13 {

		return false
	}
	child := bank.Offsets[next]

	return len(child.Data) != 0 && child.IsType(program.CodeOffset|program.CodeAsData)
}
