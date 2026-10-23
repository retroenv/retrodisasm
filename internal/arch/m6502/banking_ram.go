package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ramConstants keeps up to eight zero-page values in address order.
// Values can be constants or references to CPU registers at function entry.
// When the array is full, a new address clears the old values. A call gets
// only the RAM inputs that it reads. The written bits record all possible
// writes, including writes with unknown values. The supplied bits include
// unknown inputs, so that an unknown value does not cause repeated requests.
type ramConstants struct {
	values   [8]ramConstant
	written  [4]uint64
	supplied ramInputs
}

type ramConstant struct {
	address byte
	value   knownByte
}

func (ram *ramConstants) read(address byte) knownByte {
	for _, entry := range ram.values {
		if entry.value != (knownByte{}) && entry.address == address {
			return entry.value
		}
	}
	return knownByte{}
}

func (ram *ramConstants) write(address byte, value knownByte) {
	ram.written[address/64] |= uint64(1) << (address % 64)
	value.value &= value.mask
	values := &ram.values
	for i, entry := range values {
		if entry.value == (knownByte{}) || entry.address >= address {
			if entry.value != (knownByte{}) && entry.address == address {
				if value == (knownByte{}) {
					copy(values[i:], values[i+1:])
					values[len(values)-1] = ramConstant{}
				} else {
					values[i].value = value
				}
				return
			}
			if value == (knownByte{}) {
				return
			}
			if values[len(values)-1].value != (knownByte{}) {
				break
			}
			copy(values[i+1:], values[i:len(values)-1])
			values[i] = ramConstant{
				address: address,
				value:   value,
			}
			return
		}
	}
	if value != (knownByte{}) {
		*values = [8]ramConstant{{address: address, value: value}}
	}
}

func (ram *ramConstants) join(other ramConstants) ramConstants {
	var result ramConstants
	for _, entry := range ram.values {
		if entry.value != (knownByte{}) {
			result.write(entry.address, joinKnown(entry.value, other.read(entry.address)))
		}
	}
	for i := range result.written {
		result.written[i] = ram.written[i] | other.written[i]
		result.supplied[i] = ram.supplied[i] & other.supplied[i]
	}
	return result
}

// afterCall keeps caller constants that the called function cannot change.
// The combined write set also applies when the caller returns to its caller.
func (ram *ramConstants) afterCall(exit ramConstants) ramConstants {
	var result ramConstants
	for _, entry := range ram.values {
		if entry.value != (knownByte{}) && exit.written[entry.address/64]&(uint64(1)<<(entry.address%64)) == 0 {
			result.write(entry.address, entry.value)
		}
	}
	for _, entry := range exit.values {
		if entry.value != (knownByte{}) {
			result.write(entry.address, entry.value)
		}
	}
	for i := range result.written {
		result.written[i] = ram.written[i] | exit.written[i]
	}
	result.supplied = ram.supplied
	return result
}

func (regs registers) readMemory(mem *mapper.Mapper, state mapper.Snapshot, address uint16) knownByte {
	if address < 0x2000 && address&0x7ff < 0x100 {
		return regs.ram.read(byte(address))
	}
	if mem != nil {
		if value, ok := mem.ReadSnapshot(state, address); ok {
			return fullyKnown(value)
		}
	}
	return knownByte{}
}

func (ins flowInstruction) applyRAM(regs registers) ramConstants {
	if !ins.writesRAM() {
		return regs.ram
	}
	address, known := ins.address(regs)
	if !known {
		if base, known := ins.indexedWriteBase(regs); known && !indexedZeroPageWrite(base) {
			return regs.ram
		}
		return unknownRAM()
	}
	if address < 0x2000 && address&0x7ff < 0x100 {
		_, value, _ := ins.store(regs)
		regs.ram.write(byte(address), value)
	}
	return regs.ram
}

// indexedWriteBase returns the address before the unknown index is added.
func (ins flowInstruction) indexedWriteBase(regs registers) (uint16, bool) {
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing:
		return ins.operand, true

	case cpu6502.IndirectYAddressing:
		pointer := byte(ins.operand)
		low, high := regs.ram.read(pointer), regs.ram.read(pointer+1)
		return uint16(low.value) | uint16(high.value)<<8, low.known() && high.known()
	}
	return 0, false
}

// mapperIndexInputs requests the index of a possible mapper write.
func (ins flowInstruction) mapperIndexInputs(mem *mapper.Mapper, regs registers) dependency {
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
			return cpuDependency(index.from)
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
	low, high := regs.ram.read(pointer), regs.ram.read(pointer+1)
	address := uint16(low.value) | uint16(high.value)<<8
	if ins.op.Addressing == cpu6502.IndirectYAddressing {
		address += uint16(index.value)
	}
	return address, low.known() && high.known()
}

// indirectCPUDepends requests entry registers used in an indirect address.
// Zero-page stores can retain these references until the address is used.
func (ins flowInstruction) indirectCPUDepends(regs registers) dependency {
	var values []knownByte
	switch ins.op.Addressing {
	case cpu6502.IndirectAddressing:
		high := ins.operand&0xff00 | uint16(byte(ins.operand+1))
		values = []knownByte{regs.readMemory(nil, mapper.Snapshot{}, ins.operand),
			regs.readMemory(nil, mapper.Snapshot{}, high)}

	case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
		pointer, index := byte(ins.operand), regs.y
		if ins.op.Addressing == cpu6502.IndirectXAddressing {
			index = regs.x
			if !index.known() {
				if index.from != noEntry {
					return cpuDependency(index.from)
				}
				return 0
			}
			pointer += index.value
		}
		values = []knownByte{index, regs.ram.read(pointer), regs.ram.read(pointer + 1)}
	}
	var needs dependency
	for _, value := range values {
		if value.from != noEntry {
			needs |= cpuDependency(value.from)
		}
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
	return ramConstants{written: [4]uint64{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}}
}

// indexedZeroPageWrite checks all possible addresses of an indexed write.
// NES RAM has four mirrors. An address can also wrap at $FFFF.
func indexedZeroPageWrite(base uint16) bool {
	start, end := uint32(base), uint32(base)+0xff
	for _, page := range []uint32{0, 0x800, 0x1000, 0x1800, 0x10000} {
		if start <= page+0xff && end >= page {
			return true
		}
	}
	return false
}
