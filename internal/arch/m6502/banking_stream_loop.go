package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

const dispatchPrefixLimit = 32

type dispatchPrefix struct {
	state     mapper.Snapshot
	pc        uint16
	registers registers
	position  int
	read      bool
}

// dispatchROMCursor requires a mapped ROM read and a known indirect jump.
// A known decoder also keeps the final record separate when it returns.
func (ex *mappingExplorer) dispatchROMCursor(loc flowLocation, regs registers) (int, bool) {
	origin, mapped := ex.loopOriginOf(loc)
	if !mapped {
		return 0, false
	}
	cached := ex.dispatchPrefixes.Contains(origin)
	prefix := dispatchPrefix{
		state:     loc.state,
		pc:        loc.pc,
		registers: regs,
	}
	for range dispatchPrefixLimit {
		ins, ok := readFlowInstruction(ex.mem, prefix.state, prefix.pc)
		if !ok || ins.op.Instruction.Unofficial {
			return 0, false
		}
		if ins.op.Instruction.Name == cpu6502.JmpName {
			_, known := ins.jumpTarget(ex.mem, prefix.state, prefix.registers)
			if !prefix.read || !known || ins.op.Addressing != cpu6502.IndirectAddressing {
				return 0, false
			}
			if ex.dispatchPrefixes == nil {
				ex.dispatchPrefixes = set.New[loopOrigin]()
			}

			ex.dispatchPrefixes.Add(origin)

			return prefix.position, true
		}
		ex.dispatchPrefixRead(&prefix, ins)
		if cached && prefix.read {
			return prefix.position, true
		}
		if !ex.advanceDispatchPrefix(&prefix, ins) {
			return 0, false
		}
	}

	return 0, false
}

func (ex *mappingExplorer) dispatchPrefixRead(prefix *dispatchPrefix, ins flowInstruction) {
	if prefix.read || !ins.op.ReadsMemory(cpu6502.MemoryReadInstructions) {
		return
	}
	switch ins.op.Addressing {
	case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
	default:
		return
	}

	address, known := ins.address(prefix.registers)
	if known && address >= prgStartAddress {
		prefix.position, prefix.read = ex.views.Mapping(prefix.state).Physical(address)
	}
}

func (ex *mappingExplorer) advanceDispatchPrefix(prefix *dispatchPrefix, ins flowInstruction) bool {
	switch ins.op.Instruction.Name {
	case cpu6502.JsrName, cpu6502.RtsName, cpu6502.RtiName, cpu6502.BrkName, cpu6502.KilName:
		return false
	}

	next := prefix.pc + uint16(ins.size)
	if ins.op.Addressing == cpu6502.RelativeAddressing {
		taken, known := ins.branchOutcome(prefix.registers)
		if !known {
			return false
		}
		if taken {
			next = ins.branchTarget(next)
			if next <= prefix.pc {
				return false
			}
		}
	}

	state := prefix.state
	if address, value, store := ins.store(prefix.registers); store && ex.mem.IsRegister(address) {
		states := ex.writeStates(state, address, value)
		if len(states) != 1 {
			return false
		}
		prefix.state = states[0]
	}

	prefix.registers = ins.apply(ex.mem, state, prefix.registers)
	prefix.pc = next

	return true
}
