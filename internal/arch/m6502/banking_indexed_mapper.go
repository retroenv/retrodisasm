package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// followIndexedMapperWrite checks each possible index when the address range
// includes a mapper register. A wrapped address can also reach RAM. Both paths
// use the normal instruction handler with the corresponding index value.
// Different results make the supplied index values speculative. Equal mapper
// results keep the original CPU values and do not require an index guess.
func (ex *mappingExplorer) followIndexedMapperWrite(work flowWork, ins flowInstruction) bool {
	index, possible := ins.unknownMapperIndex(ex.mem, work.registers)
	if !possible {
		return false
	}
	modeled, bankNeeds, cpuNeeds := ex.indexedWriteNeeds(work, ins, index)
	if !modeled {
		return false
	}
	if bankNeeds != 0 {
		ex.suspend(work, bankNeeds)
		return true
	}
	if cpuNeeds != 0 {
		ex.trace(work.location.state).stops.Add(work.location.pc)
		ex.addStop(work.location, prgWindows)
		ex.depend(work.location.context, cpuNeeds)

		return true
	}
	if address, value, uniform := ex.uniformIndexedWrite(work, ins, index); uniform {
		next := work.location
		next.pc += uint16(ins.size)
		next.branch = false
		regs := ins.apply(ex.mem, work.location.state, work.registers)
		ex.followWrite(work.location, next, regs, address, value)

		return true
	}
	for value := range 256 {
		if byte(value)&index.mask != index.value {
			continue
		}
		next := work
		next.location.speculative = true
		next.registers = ins.withWriteIndex(work.registers, byte(value))
		if ex.currentInputs(next.location.context) {
			ex.executeInstruction(next, ins)
		}
	}

	return true
}

// uniformIndexedWrite requires the same complete mapper result for every
// compatible index. Shared RAM and register reads require separate paths.
func (ex *mappingExplorer) uniformIndexedWrite(work flowWork, ins flowInstruction,
	index knownByte) (uint16, knownByte, bool) {

	if ins.op.Instruction.Name != cpu6502.StaName {
		return 0, knownByte{}, false
	}
	var first bool
	var result mapper.Snapshot
	var representative uint16
	var stored knownByte
	for value := range 256 {
		if byte(value)&index.mask != index.value {
			continue
		}
		regs := ins.withWriteIndex(work.registers, byte(value))
		address, data, known := ins.mapperStore(ex.mem, work.location.state, regs)
		if !known || !ex.mem.IsRegister(address) {
			return 0, knownByte{}, false
		}
		if _, access := ex.mem.RAM(work.location.state, address); access != 0 {
			return 0, knownByte{}, false
		}
		states := ex.writeStates(work.location.state, address, data)
		if len(states) != 1 || first && states[0] != result {
			return 0, knownByte{}, false
		}
		if !first {
			first = true
			result = states[0]
			representative = address
			stored = data
		}
	}

	return representative, stored, first
}

func (ex *mappingExplorer) indexedWriteNeeds(work flowWork, ins flowInstruction,
	index knownByte) (bool, uint8, dependency) {

	var modeled bool
	var bankNeeds uint8
	var cpuNeeds dependency
	for value := range 256 {
		if byte(value)&index.mask != index.value {
			continue
		}
		regs := ins.withWriteIndex(work.registers, byte(value))
		address, stored, known := ins.mapperStore(ex.mem, work.location.state, regs)
		if !known || !ex.mem.IsRegister(address) {
			continue
		}
		modeled = true
		bankNeeds |= ex.mem.WriteDepends(work.location.state, address, stored.value, stored.mask)
		if stored.from != noEntry {
			cpuNeeds |= cpuDependency(stored.from)
		}
	}

	return modeled, bankNeeds, cpuNeeds
}

func (ins flowInstruction) unknownMapperIndex(mem *mapper.Mapper, regs registers) (knownByte, bool) {
	if ins.op.Instruction.Unofficial || !ins.writesRAM() {
		return knownByte{}, false
	}
	base, known := ins.indexedWriteBase(regs)
	if !known {
		return knownByte{}, false
	}
	index := regs.y
	if ins.op.Addressing == cpu6502.AbsoluteXAddressing {
		index = regs.x
	}

	if index.known() {
		return knownByte{}, false
	}
	for value := range 256 {
		if byte(value)&index.mask == index.value && mem.IsRegister(base+uint16(value)) {
			return index, true
		}
	}

	return knownByte{}, false
}

func (ins flowInstruction) withWriteIndex(regs registers, value byte) registers {
	known := fullyKnown(value)
	if ins.op.Addressing == cpu6502.AbsoluteXAddressing {
		regs.x = known
		if regs.equal&equalAX != 0 {
			regs.a = known
		}

		if regs.equal&equalXY != 0 {
			regs.y = known
		}
	} else {
		regs.y = known
		if regs.equal&equalAY != 0 {
			regs.a = known
		}

		if regs.equal&equalXY != 0 {
			regs.x = known
		}
	}

	return regs
}
