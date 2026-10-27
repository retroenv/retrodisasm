package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const ramInterruptInstructions = 16
const ramInterruptCodeSize = ramInterruptInstructions * cpu6502.MaxOpcodeSize

type ramInterruptStatus uint8

const (
	ramInterruptUnknown ramInterruptStatus = iota
	ramInterruptWaiting
	ramInterruptComplete
)

type ramInterruptProgram struct {
	target ramInterruptTarget
	state  mapper.Snapshot
	regs   registers
	status ramInterruptStatus
	jump   bool
}

type ramInterruptScan struct {
	program    ramInterruptProgram
	code       []uint16
	writes     []uint16
	stackWrite bool
}

type ramInterruptInstruction struct {
	ins    flowInstruction
	bytes  [3]uint16
	status ramInterruptStatus
}

func (ex *mappingExplorer) ramInterruptCodeWrite(state mapper.Snapshot, entry, written uint16) bool {
	base, access := memoryRAM(ex.mem, state, entry)
	if access != mapper.RAMRead|mapper.RAMWrite || ex.mem.IsRegister(entry) {
		return false
	}
	if entry < 0x2000 {
		return written < 0x800 && (written-base)&0x7ff < ramInterruptCodeSize
	}

	return written >= base && written-base < ramInterruptCodeSize
}

// readRAMInterruptProgram requires complete instructions on one assignment
// path. The prefix starts with fresh CPU and RAM values at the interrupt.
func (ex *mappingExplorer) readRAMInterruptProgram(loc flowLocation, entry uint16,
	ram ramConstants) ramInterruptProgram {

	return ex.readRAMTransferProgram(loc, entry, ram, registers{})
}

// readRAMTransferProgram checks a RAM prefix before its jump into PRG ROM.
// The caller supplies the CPU values for an ordinary jump. Interrupts use
// fresh values because the assignment and interrupt can occur at different times.
func (ex *mappingExplorer) readRAMTransferProgram(loc flowLocation, entry uint16, ram ramConstants,
	regs registers) ramInterruptProgram {

	scan := ramInterruptScan{
		program: ramInterruptProgram{
			target: ramInterruptTarget{
				entry: entry,
			},
			state: loc.state,
			regs:  regs,
		},
	}
	pc := entry
	for range ramInterruptInstructions {
		loc.state = scan.program.state
		info := ex.readRAMInterruptInstruction(loc, pc, ram)
		if info.ins.op.Instruction != nil && info.ins.op.Instruction.Name == cpu6502.JmpName &&
			info.ins.op.Addressing == cpu6502.AbsoluteAddressing {

			scan.code = append(scan.code, info.bytes[:]...)
			scan.program.jump = !ramInterruptWritesCode(scan.code, scan.writes, scan.stackWrite)
			scan.program.status = info.status
			if info.status == ramInterruptComplete {
				scan.program.status = ramInterruptUnknown
				if scan.program.jump && ex.isExecutable(info.ins.operand) {
					scan.program.target.address = info.ins.operand
					scan.program.status = ramInterruptComplete
				}
			}

			return scan.program
		}
		if info.status != ramInterruptComplete {
			scan.program.status = info.status
			return scan.program
		}
		ins := info.ins
		scan.code = append(scan.code, info.bytes[:ins.size]...)
		if ins.op.Addressing == cpu6502.RelativeAddressing || ins.op.Instruction.Name == cpu6502.JsrName ||
			cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name) {

			return scan.program
		}
		if ex.requireRAMTransferInputs(loc, ins, scan.program.regs) {
			scan.program.status = ramInterruptWaiting
			return scan.program
		}
		if !ex.applyRAMInterruptPrefix(&scan, info, ram) {
			return scan.program
		}
		pc += uint16(ins.size)
	}

	return scan.program
}

func (ex *mappingExplorer) applyRAMInterruptPrefix(scan *ramInterruptScan, info ramInterruptInstruction,
	ram ramConstants) bool {

	ins := info.ins
	if ins.writesRAM() {
		address, known := ins.address(scan.program.regs)
		if !known {
			return false
		}
		physical, access := memoryRAM(ex.mem, scan.program.state, address)
		if access&mapper.RAMWrite != 0 {
			scan.writes = append(scan.writes, physical)
		}
	}

	after, valid := ex.interruptPrefixWrite(scan.program.state, ins, scan.program.regs)
	if !valid {
		return false
	}
	scan.stackWrite = scan.stackWrite || ins.op.Instruction.Name == cpu6502.PhaName || ins.op.Instruction.Name == cpu6502.PhpName
	for i := range ins.size {
		scan.program.target.prefix[int(scan.program.target.size)+i] = ram.read(info.bytes[i]).value
	}

	scan.program.target.size += uint8(ins.size)
	scan.program.regs = ins.apply(ex.mem, scan.program.state, scan.program.regs)
	scan.program.state = after

	return true
}

func (ex *mappingExplorer) readRAMInterruptInstruction(loc flowLocation, pc uint16,
	ram ramConstants) ramInterruptInstruction {

	info := ramInterruptInstruction{}
	addresses, valid := ex.ramInterruptBytes(loc.state, pc)
	if !valid {
		return info
	}
	info.bytes = addresses
	opcode := ram.read(addresses[0])
	if !opcode.known() {
		info.status = ex.ramInterruptInputStatus(loc, addresses[:1], ram)
		return info
	}
	op := cpu6502.Opcodes[opcode.value]
	if op.Instruction == nil || op.Instruction.Unofficial {
		return info
	}
	info.ins = flowInstruction{
		op:   op,
		size: flowInstructionSize(op),
	}
	for i := 1; i < info.ins.size; i++ {
		value := ram.read(addresses[i])
		if !value.known() {
			info.status = ex.ramInterruptInputStatus(loc, addresses[:info.ins.size], ram)
			return info
		}
		info.ins.operand |= uint16(value.value) << (8 * (i - 1))
	}

	info.status = ramInterruptComplete

	return info
}

func (ex *mappingExplorer) ramInterruptInputStatus(loc flowLocation, bytes []uint16,
	ram ramConstants) ramInterruptStatus {

	if ex.requireRAMInterruptInputs(loc, bytes, ram) {
		return ramInterruptWaiting
	}

	return ramInterruptUnknown
}

func (ex *mappingExplorer) replayRAMInterruptTarget(state mapper.Snapshot,
	target ramInterruptTarget) ramInterruptProgram {

	if int(target.size)+3 > ramInterruptCodeSize {
		return ramInterruptProgram{}
	}
	var ram ramConstants
	code := append(slices.Clone(target.prefix[:target.size]), 0x4c, byte(target.address), byte(target.address>>8))
	for i, value := range code {
		address := target.entry + uint16(i)
		physical, access := memoryRAM(ex.mem, state, address)
		if access != mapper.RAMRead|mapper.RAMWrite || ex.mem.IsRegister(address) {
			return ramInterruptProgram{}
		}
		ram.write(physical, fullyKnown(value))
	}

	return ex.readRAMInterruptProgram(flowLocation{
		context: rootContext,
		state:   state,
	}, target.entry, ram)
}

func ramInterruptWritesCode(code, writes []uint16, stackWrite bool) bool {
	for _, address := range code {
		if slices.Contains(writes, address) || stackWrite && address >= 0x100 && address < 0x200 {
			return true
		}
	}

	return false
}
