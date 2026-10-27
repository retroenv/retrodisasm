package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

// ramCodeValues records reachable instruction bytes. RAM data values do not
// identify the program, so that loops can join their changing data values.
func (ex *mappingExplorer) ramCodeValues(state mapper.Snapshot, entry uint16, ram ramConstants) ramValues {
	seen := set.New[uint16]()
	pending := []uint16{entry}
	var inputs ramInputs
	loc := flowLocation{
		context: rootContext,
		state:   state,
	}
	for len(pending) > 0 {
		pc := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen.Contains(pc) {
			continue
		}
		seen.Add(pc)
		info := ex.readRAMInterruptInstruction(loc, pc, ram)
		if info.status != ramInterruptComplete {
			continue
		}
		for _, address := range info.bytes[:info.ins.size] {
			inputs.add(address)
		}

		pending = append(pending, ramCodeSuccessors(pc, info.ins)...)
	}

	return ram.values.selectInputs(inputs)
}

func (ex *mappingExplorer) ramChangesCode(work ramWork, ins flowInstruction) bool {
	code := work.location.code
	if ins.op.Instruction.Name == cpu6502.PhaName || ins.op.Instruction.Name == cpu6502.PhpName ||
		ins.op.Instruction.Name == cpu6502.JsrName {

		for address := range code.entries() {
			if address >= cpu6502.StackBase && address < cpu6502.StackBase+256 {
				return true
			}
		}
	}

	if !ins.writesRAM() {
		return false
	}
	address, known := ins.address(work.registers)
	if !known {
		return true
	}
	physical, access := ex.mem.RAM(work.location.source.state, address)

	return access&mapper.RAMWrite != 0 && code.read(physical).known()
}

func ramCodeSuccessors(pc uint16, ins flowInstruction) []uint16 {
	next := pc + uint16(ins.size)
	if ins.op.Addressing == cpu6502.RelativeAddressing {
		return []uint16{next, next + uint16(int16(int8(ins.operand)))}
	}
	if ins.op.Instruction.Name == cpu6502.JmpName {
		if ins.op.Addressing == cpu6502.AbsoluteAddressing && ins.operand < prgStartAddress {
			return []uint16{ins.operand}
		}
		return nil
	}
	if ins.op.Instruction.Name != cpu6502.JsrName &&
		cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) {

		return nil
	}

	return []uint16{next}
}

func ramCodeMatches(code ramValues, info ramInterruptInstruction, ram ramConstants) bool {
	for _, address := range info.bytes[:info.ins.size] {
		if expected := code.read(address); !expected.known() || expected.value != ram.read(address).value {
			return false
		}
	}

	return true
}
