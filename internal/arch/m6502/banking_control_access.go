package m6502

import (
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const (
	// latchAddressKnown is the mask of a latch read address with all bits known.
	latchAddressKnown uint16 = 0xffff
	// latchPageKnown is the mask of a latch read address with a known high byte.
	latchPageKnown uint16 = 0xff00
)

type latchRead struct {
	address uint16
	mask    uint16
}

type latchReads struct {
	addresses [3]latchRead
	count     int
}

// followLatchRead keeps a control read from continuing in the previous bank.
// A final store to the latch supplies the value after its dummy read.
func (ex *mappingExplorer) followLatchRead(work flowWork, next flowLocation, ins flowInstruction) bool {
	if !ex.mem.HasLatchReads() {
		return false
	}
	if address, _, known := ins.store(work.registers); known && ex.mem.IsRegister(address) {
		return false
	}
	loc := work.location
	state := loc.state
	reads := ins.latchReads(work.registers)
	for _, read := range reads.addresses[:reads.count] {
		state, _ = ex.mem.ReadBankLatch(state, read.address, read.mask)
	}

	if state == loc.state {
		return false
	}

	ex.stopAt(loc, ex.views.Mapping(loc.state).Changed(ex.views.Mapping(state)))
	next.state = state
	loc.state = state
	regs := ins.apply(ex.mem, state, work.registers)
	ex.followInstruction(loc, next, regs, ins)

	return true
}

func (ex *mappingExplorer) followMapperWrite(work flowWork, next flowLocation, ins flowInstruction) bool {
	loc := work.location
	address, value, known := ins.mapperStore(ex.mem, loc.state, work.registers)
	if !known {
		return false
	}
	if _, handled := ex.mem.Write(loc.state, address, value.value); !handled {
		return false
	}
	if depends := ex.mem.WriteDepends(loc.state, address, value.value, value.mask); depends != 0 {
		ex.suspend(work, depends)
		return true
	}
	if ex.requireValueInput(loc, value.from) {
		ex.stopAt(loc, prgWindows)
		return true
	}

	regs := ins.apply(ex.mem, loc.state, work.registers)
	ex.followWrite(loc, next, regs, address, value)

	return true
}

// latchReads includes effective reads and indexed dummy reads. Unknown
// address bits can select a control port. Instruction fetches stay in PRG ROM.
func (ins flowInstruction) latchReads(regs registers) latchReads {
	var reads latchReads
	if ins.op.Instruction.Name == cpu6502.JmpName {
		if ins.op.Addressing == cpu6502.IndirectAddressing {
			reads.add(ins.operand, latchAddressKnown)
			reads.add(samePageNext(ins.operand), latchAddressKnown)
		}

		return reads
	}
	read := ins.op.ReadsMemory(cpu6502.MemoryReadInstructions) ||
		ins.op.ReadWritesMemory(cpu6502.MemoryReadWriteInstructions) || ins.op.Instruction.Name == cpu6502.NopName
	switch ins.op.Addressing {
	case cpu6502.AbsoluteAddressing:
		if read {
			reads.add(ins.operand, latchAddressKnown)
		}

	case cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing:
		index := regs.x
		if ins.op.Addressing == cpu6502.AbsoluteYAddressing {
			index = regs.y
		}

		reads.indexed(ins.operand, index, read, ins.writesRAM())

	case cpu6502.IndirectXAddressing:
		if read {
			address, mask := ins.indirectLatchAddress(regs)
			reads.add(address, mask)
		}

	case cpu6502.IndirectYAddressing:
		reads.indirectY(byte(ins.operand), regs, read, ins.writesRAM())
	}

	return reads
}

func (ins flowInstruction) indirectLatchAddress(regs registers) (uint16, uint16) {
	if !regs.x.known() {
		return 0, 0
	}
	pointer := byte(ins.operand) + regs.x.value
	low := regs.ram.read(uint16(pointer))
	high := regs.ram.read(uint16(pointer + 1))

	return pointerWord(low, high)
}

func (reads *latchReads) add(address, mask uint16) {
	reads.addresses[reads.count] = latchRead{
		address: address,
		mask:    mask,
	}
	reads.count++
}

func (reads *latchReads) indexed(base uint16, index knownByte, read, write bool) {
	if !index.known() {
		if read || write {
			reads.add(base, latchPageKnown)
		}

		if read && (base+0xff)&0xff00 != base&0xff00 {
			reads.add(base+0xff, latchPageKnown)
		}

		return
	}
	address := base + uint16(index.value)
	if write || read && address&0xff00 != base&0xff00 {
		reads.add(base&0xff00|address&0xff, latchAddressKnown)
	}

	if read {
		reads.add(address, latchAddressKnown)
	}
}

func (reads *latchReads) indirectY(pointer byte, regs registers, read, write bool) {
	low := regs.ram.read(uint16(pointer))
	high := regs.ram.read(uint16(pointer + 1))
	low, carry := addKnown(low, regs.y, fullyKnown(0), false)
	if write || read && (!carry.known() || carry.value != 0) {
		reads.add(pointerWord(low, high))
	}

	if !read {
		return
	}
	for value := range byte(2) {
		if carry.mask&1 != 0 && carry.value != value {
			continue
		}
		reads.add(pointerWord(low, high.add(value)))
	}
}

// pointerWord joins the bytes of a pointer. It returns the address and the
// mask of its known bits.
func pointerWord(low, high knownByte) (uint16, uint16) {
	return uint16(high.value)<<8 | uint16(low.value), uint16(high.mask)<<8 | uint16(low.mask)
}
