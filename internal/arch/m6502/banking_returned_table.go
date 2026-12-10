package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

const opcodeLdaIndirectY = 0xb1

type returnedWordTable struct {
	state mapper.Snapshot
	table splitDispatch
}

// rememberReturnedWordTable records ROM words copied to a RAM pointer.
// A later indirect jump can use the pointer in another helper.
func (ex *mappingExplorer) rememberReturnedWordTable(loc, next flowLocation, regs registers, ins flowInstruction) {
	if ins.op.Instruction.Name != cpu6502.StaName ||
		ins.op.Addressing != cpu6502.ZeroPageAddressing && ins.op.Addressing != cpu6502.AbsoluteAddressing {

		return
	}
	if loc.pc < prgStartAddress+2 {
		return
	}
	previous, valid := ex.mem.ReadSnapshot(loc.state, loc.pc-2)
	if !valid || previous != opcodeLdaIndirectY {
		return
	}

	end := loc
	end.pc = next.pc
	for size := 9; size <= 11 && int(end.pc) >= prgStartAddress+size; size++ {
		code, known := ex.splitDispatchCode(end, end.pc-uint16(size))
		if !known || len(code) < 2 || code[0] != opcodeLdaIndirectY {
			continue
		}
		ex.rememberReturnedWordCode(loc.state, regs, code, ins.operand)
	}
}

func (ex *mappingExplorer) rememberReturnedWordCode(state mapper.Snapshot, regs registers, code []byte, last uint16) {
	converted, valid := ex.returnedWordCode(state, regs, code)
	if !valid {
		return
	}
	for _, pointer := range []uint16{last, samePagePrevious(last)} {
		table, known := splitDispatchTable(converted, pointer)
		low, high, ram := indirectRAMPointer(ex.mem, state, pointer)
		sourceRAM := [2]uint16{uint16(code[1]), uint16(code[1] + 1)}
		if !known || !table.interleaved || !ram || low == high ||
			slices.Contains(sourceRAM[:], low) || slices.Contains(sourceRAM[:], high) ||
			ex.mem.IsRegister(pointer) || ex.mem.IsRegister(samePageNext(pointer)) {

			continue
		}
		key := [2]uint16{low, high}
		source := returnedWordTable{
			state: state,
			table: table,
		}
		if ex.returnedWordTables == nil {
			ex.returnedWordTables = make(map[[2]uint16][]returnedWordTable)
		}

		if !slices.Contains(ex.returnedWordTables[key], source) {
			ex.returnedWordTables[key] = append(ex.returnedWordTables[key], source)
		}
	}
}

// returnedWordCode converts two indirect reads for the existing word-table check.
func (ex *mappingExplorer) returnedWordCode(state mapper.Snapshot, regs registers, code []byte) ([]byte, bool) {
	load := flowInstruction{
		op:      cpu6502.Opcodes[opcodeLdaIndirectY],
		operand: uint16(code[1]),
	}
	regs.y = fullyKnown(0)
	base, known := load.address(regs)
	if !known || base < prgStartAddress {
		return nil, false
	}
	if _, mapped := ex.mem.ReadSnapshot(state.WithoutGuesses(), base); !mapped {
		return nil, false
	}

	pointer := code[1]
	converted := make([]byte, 0, len(code)+2)
	for len(code) > 0 {
		size := flowInstructionSize(cpu6502.Opcodes[code[0]])
		if len(code) < size {
			return nil, false
		}
		switch code[0] {
		case opcodeLdaIndirectY:
			if code[1] != pointer {
				return nil, false
			}
			converted = append(converted, opcodeLdaAbsoluteY, byte(base), byte(base>>8))

		case opcodeStaZeroPage, opcodeStaAbsolute, opcodeIny, opcodeDey:
			converted = append(converted, code[:size]...)

		default:
			return nil, false
		}

		code = code[size:]
	}

	return converted, true
}

// seedReturnedWordTargets uses fresh roots for other callbacks in a used table.
// Their CPU and RAM effects cannot return to the selected callback's caller.
func (ex *mappingExplorer) seedReturnedWordTargets(loc flowLocation, jump flowInstruction, target uint16) {
	low, high, ram := indirectRAMPointer(ex.mem, loc.state, jump.operand)
	if !ram {
		return
	}
	for _, source := range ex.returnedWordTables[[2]uint16{low, high}] {
		entries := ex.tableDataPointers(source.state, source.table, 0)
		hasTarget := slices.ContainsFunc(entries, func(entry splitDispatchEntry) bool {
			return entry.target == target
		})
		if !hasTarget {
			continue
		}
		for _, entry := range entries {
			if entry.target != target {
				ex.seedReturnedWordTarget(loc.state, entry.target)
			}
		}
	}
}

func (ex *mappingExplorer) seedReturnedWordTarget(state mapper.Snapshot, target uint16) {
	if _, known := ex.mem.ReadSnapshot(state.WithoutGuesses(), target); !known || !ex.plausibleCode(state, target) {
		return
	}
	key := callEntry{
		state:       state,
		pc:          target,
		speculative: true,
	}
	if ex.returnedWordTargets.Contains(key) {
		return
	}
	if ex.returnedWordTargets == nil {
		ex.returnedWordTargets = set.New[callEntry]()
	}

	ex.returnedWordTargets.Add(key)
	ex.seedEntries([]mapper.Entry{
		{
			State:       state,
			Address:     target,
			Speculative: true,
		},
	})
}
