package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ramConstants keeps up to eight zero-page constants in address order.
// An empty slot has no known bits. When the array is full, a new address
// clears the old constants. A call starts with no RAM constants. Returns
// keep the constants that the called function writes. Unknown writes clear them.
type ramConstants [8]ramConstant

type ramConstant struct {
	address byte
	value   knownByte
}

func (ram *ramConstants) read(address byte) knownByte {
	for _, entry := range ram {
		if entry.value.mask != 0 && entry.address == address {
			return entry.value
		}
	}
	return knownByte{}
}

func (ram *ramConstants) write(address byte, value knownByte) {
	value.from = noEntry
	value.value &= value.mask
	for i, entry := range ram {
		if entry.value.mask == 0 || entry.address >= address {
			if entry.value.mask != 0 && entry.address == address {
				if value.mask == 0 {
					copy(ram[i:], ram[i+1:])
					ram[len(ram)-1] = ramConstant{}
				} else {
					ram[i].value = value
				}
				return
			}
			if value.mask == 0 {
				return
			}
			if ram[len(ram)-1].value.mask != 0 {
				break
			}
			copy(ram[i+1:], ram[i:len(ram)-1])
			ram[i] = ramConstant{
				address: address,
				value:   value,
			}
			return
		}
	}
	if value.mask != 0 {
		*ram = ramConstants{{address: address, value: value}}
	}
}

func (ram *ramConstants) join(other ramConstants) ramConstants {
	var result ramConstants
	for _, entry := range ram {
		if entry.value.mask != 0 {
			result.write(entry.address, joinKnown(entry.value, other.read(entry.address)))
		}
	}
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
	if ins.op.Addressing == cpu6502.AccumulatorAddressing {
		return regs.ram
	}
	if !ins.op.WritesMemory(cpu6502.MemoryWriteInstructions) &&
		!ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions) {

		return regs.ram
	}
	address, known := ins.address(regs)
	if !known {
		return ramConstants{}
	}
	if address < 0x2000 && address&0x7ff < 0x100 {
		_, value, _ := ins.store(regs)
		regs.ram.write(byte(address), value)
	}
	return regs.ram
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
