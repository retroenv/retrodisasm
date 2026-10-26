package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ramConstants keeps the values of CPU and cartridge RAM bytes.
// Values can be constants or references to CPU registers and RAM at function entry.
// A call gets only the RAM inputs that it reads. The written bits record all
// possible writes, including writes with unknown values. The supplied bits
// include unknown inputs, so that an unknown value does not cause repeated requests.
// Function analyses keep sources for unknown reads. Root reads have no caller.
type ramConstants struct {
	values   ramValues
	written  ramInputs
	supplied ramInputs
	sources  bool
}

func (ram *ramConstants) read(address uint16) knownByte {
	return ram.values.read(address)
}

// canResolve reports whether a value is known or can still come from a caller.
func (ram *ramConstants) canResolve(address uint16) bool {
	value := ram.read(address)
	return value.known() || value.from != noEntry || ram.missing(address)
}

func (ram *ramConstants) write(address uint16, value knownByte) {
	ram.written.add(address)
	value.value &= value.mask
	ram.values.write(address, value)
}

func (ram *ramConstants) join(other ramConstants) ramConstants {
	result := ramConstants{
		values:  ram.values.join(other.values),
		sources: ram.sources || other.sources,
	}
	result.written = ram.written.union(other.written)
	result.supplied = ram.supplied.intersect(other.supplied)

	return result
}

// afterCall keeps caller constants that the called function cannot change.
// The combined write set also applies when the caller returns to its caller.
func (ram *ramConstants) afterCall(exit ramConstants) ramConstants {
	result := ramConstants{
		values:  ram.values.afterCall(exit.values, exit.written),
		sources: ram.sources,
	}
	result.written = ram.written.union(exit.written)
	result.supplied = ram.supplied

	return result
}

func (regs registers) readMemory(mem *mapper.Mapper, state mapper.Snapshot, address uint16) knownByte {
	if offset, access := memoryRAM(mem, state, address); access != 0 {
		if access&mapper.RAMRead != 0 {
			return regs.ram.readInput(offset)
		}
		return knownByte{}
	}
	if mem != nil {
		if value, ok := mem.ReadSnapshot(state, address); ok {
			return fullyKnown(value)
		}
	}

	return knownByte{}
}

// mapperStore includes memory operations on a register that shares RAM.
// The final write selects the bank and keeps the full result in RAM.
func (ins flowInstruction) mapperStore(mem *mapper.Mapper, state mapper.Snapshot,
	regs registers) (uint16, knownByte, bool) {

	if address, value, known := ins.store(regs); known {
		return address, value, true
	}
	if ins.op.Instruction.Unofficial || !ins.writesRAM() ||
		!ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions) {

		return 0, knownByte{}, false
	}
	address, known := ins.address(regs)
	if !known || !mem.IsRegister(address) {
		return 0, knownByte{}, false
	}
	if _, access := mem.RAM(state, address); access&mapper.RAMRead == 0 {
		return 0, knownByte{}, false
	}
	value := ins.modifiedMemory(regs.readMemory(mem, state, address), regs.carry)

	return address, value, true
}

func (ins flowInstruction) applyRAM(mem *mapper.Mapper, state mapper.Snapshot, regs registers) ramConstants {
	switch ins.op.Instruction.Name {
	case cpu6502.PhaName, cpu6502.PhpName, cpu6502.JsrName:
		var stack ramInputs
		stack.addRange(0x100, 0x200)
		return regs.ram.clear(stack)
	}

	if !ins.writesRAM() {
		return regs.ram
	}
	address, known := ins.address(regs)
	if !known {
		return ins.unknownRAMWrite(mem, state, regs)
	}
	offset, access := memoryRAM(mem, state, address)
	if access&mapper.RAMUnknown != 0 {
		regs.ram.write(offset, knownByte{})
	} else if access&mapper.RAMWrite != 0 {
		_, value, _ := ins.store(regs)
		if ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions) {
			value = ins.modifiedMemory(regs.readMemory(mem, state, address), regs.carry)
		}

		regs.ram.write(offset, value)
	}

	return regs.ram
}

// modifiedMemory returns the value written by an official memory operation.
// Shifts and rotations keep each bit that the inputs determine.
func (ins flowInstruction) modifiedMemory(value, carry knownByte) knownByte {
	switch ins.op.Instruction.Name {
	case cpu6502.IncName:
		return value.add(1)
	case cpu6502.DecName:
		return value.add(0xff)
	case cpu6502.AslName, cpu6502.LsrName:
		return rotateKnown(value, fullyKnown(0), ins.op.Instruction.Name == cpu6502.AslName)
	case cpu6502.RolName, cpu6502.RorName:
		return rotateKnown(value, carry, ins.op.Instruction.Name == cpu6502.RolName)
	default:
		return knownByte{}
	}
}

// indexedWriteBase returns the address before the unknown index is added.
func (ins flowInstruction) indexedWriteBase(regs registers) (uint16, bool) {
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing:
		return ins.operand, true

	case cpu6502.IndirectYAddressing:
		pointer := byte(ins.operand)
		low := regs.ram.read(uint16(pointer))
		high := regs.ram.read(uint16(pointer + 1))

		return uint16(low.value) | uint16(high.value)<<8, low.known() && high.known()
	}

	return 0, false
}

// indexedWriteRange bounds the possible addresses before CPU address wrap.
// Known pointer and index bits can exclude RAM from an uncertain store.
func (ins flowInstruction) indexedWriteRange(regs registers) (uint32, uint32, bool) {
	first := ins.operand
	last := first
	index := regs.y
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing:
		index = regs.x

	case cpu6502.AbsoluteYAddressing:

	case cpu6502.IndirectYAddressing:
		pointer := byte(ins.operand)
		low := regs.ram.read(uint16(pointer))
		high := regs.ram.read(uint16(pointer + 1))
		if low.mask|high.mask == 0 {
			return 0, 0, false
		}

		first = uint16(low.value) | uint16(high.value)<<8
		last = uint16(low.value|^low.mask) | uint16(high.value|^high.mask)<<8

	default:
		return 0, 0, false
	}

	return uint32(first) + uint32(index.value), uint32(last) + uint32(index.value|^index.mask) + 1, true
}

// mapperIndexSource identifies the index of a possible mapper write.
func (ins flowInstruction) mapperIndexSource(mem *mapper.Mapper, regs registers) valueSource {
	if !ins.writesRAM() {
		return 0
	}
	var index knownByte
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing:
		index = regs.x
	case cpu6502.AbsoluteYAddressing:
		index = regs.y
	default:
		return 0
	}

	if index.from == noEntry {
		return 0
	}
	for offset := range uint16(256) {
		if mem.IsRegister(ins.operand + offset) {
			return index.from
		}
	}

	return 0
}

// writesRAM excludes accumulator operations that only read their operand.
// The shared read/write category also includes ADC, SBC, ORA, and EOR.
func (ins flowInstruction) writesRAM() bool {
	if ins.op.Addressing == cpu6502.AccumulatorAddressing {
		return false
	}
	switch ins.op.Instruction.Name {
	case cpu6502.AdcName, cpu6502.SbcName, cpu6502.OraName, cpu6502.EorName:
		return false
	}

	return ins.op.WritesMemory(cpu6502.MemoryWriteInstructions) ||
		ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions)
}

// indirectAddress resolves an indexed pointer in zero page. Pointer-byte
// reads wrap in zero page; addition of Y wraps in the full address space.
func (ins flowInstruction) indirectAddress(regs registers) (uint16, bool) {
	pointer := byte(ins.operand)
	index := regs.y
	if ins.op.Addressing == cpu6502.IndirectXAddressing {
		index = regs.x
		pointer += index.value
	}

	if !index.known() {
		return 0, false
	}
	low := regs.ram.read(uint16(pointer))
	high := regs.ram.read(uint16(pointer + 1))
	address := uint16(low.value) | uint16(high.value)<<8
	if ins.op.Addressing == cpu6502.IndirectYAddressing {
		address += uint16(index.value)
	}

	return address, low.known() && high.known()
}

// indirectInputs requests entry values used in an indirect address.
// RAM stores can retain these references until the address is used.
func (ins flowInstruction) indirectInputs(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueInputs {
	var needs valueInputs
	var values []knownByte
	switch ins.op.Addressing {
	case cpu6502.IndirectAddressing:
		high := ins.operand&0xff00 | uint16(byte(ins.operand+1))
		values = []knownByte{regs.readMemory(mem, state, ins.operand), regs.readMemory(mem, state, high)}

	case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
		pointer := byte(ins.operand)
		index := regs.y
		if ins.op.Addressing == cpu6502.IndirectXAddressing {
			index = regs.x
			if !index.known() {
				needs.add(index.from)
				return needs
			}
			pointer += index.value
		}

		low := regs.ram.readInput(uint16(pointer))
		high := regs.ram.readInput(uint16(pointer + 1))
		values = []knownByte{low, high}
		// Request the index with pointer inputs that callers can still supply.
		// A byte that was supplied or written as unknown cannot be resolved.
		if regs.ram.canResolve(uint16(pointer)) && regs.ram.canResolve(uint16(pointer+1)) {
			values = append(values, index)
		}
	}

	for _, value := range values {
		needs.add(value.from)
	}

	return needs
}

// jumpTarget reads a known indirect pointer with the 6502 page-wrap behavior.
func (ins flowInstruction) jumpTarget(mem *mapper.Mapper, state mapper.Snapshot, regs registers) (uint16, bool) {
	if ins.op.Addressing == cpu6502.AbsoluteAddressing {
		return ins.operand, true
	}
	if ins.op.Addressing != cpu6502.IndirectAddressing {
		return 0, false
	}
	low := regs.readMemory(mem, state, ins.operand)
	highAddress := ins.operand&0xff00 | uint16(byte(ins.operand+1))
	high := regs.readMemory(mem, state, highAddress)

	return uint16(low.value) | uint16(high.value)<<8, low.known() && high.known()
}

func unknownRAM() ramConstants {
	return ramConstants{written: allRAMInputs}
}
