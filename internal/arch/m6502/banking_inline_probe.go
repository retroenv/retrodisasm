package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type inlineReaderPath struct {
	pc   uint16
	regs registers
}

// readsReturnAddressData checks a bounded helper prefix. Each path must read
// bytes after the pulled return address before it changes the pointer or exits.
func (ex *mappingExplorer) readsReturnAddressData(state mapper.Snapshot, start uint16) bool {
	pointer, pc, ok := ex.inlineReaderPrefix(state, start)
	if !ok {
		return false
	}
	pending := []inlineReaderPath{{
		pc: pc,
	}}
	budget := jumpEngineMaxContextSize
	for len(pending) != 0 {
		path := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if !ex.inlineReaderPath(state, start, pointer, path, &pending, &budget) {
			return false
		}
	}

	return true
}

func (ex *mappingExplorer) inlineReaderPath(state mapper.Snapshot, start uint16, pointer byte, path inlineReaderPath,
	pending *[]inlineReaderPath, budget *int) bool {

	for *budget > 0 && path.pc >= start && int(path.pc-start) < jumpEngineMaxContextSize {
		*budget--
		ins, valid := ex.inlineReaderStep(state, path.pc)
		if !valid || int(path.pc-start)+ins.size >= jumpEngineMaxContextSize {
			return false
		}
		if ins.op.Addressing == cpu6502.IndirectYAddressing && ins.operand == uint16(pointer) &&
			path.regs.y.known() && path.regs.y.value != 0 {

			return true
		}
		next := path.pc + uint16(ins.size)
		if ins.op.Addressing == cpu6502.RelativeAddressing {
			target := next + uint16(int8(ins.operand))
			if target <= path.pc {
				return false
			}
			*pending = append(*pending, inlineReaderPath{
				pc:   target,
				regs: path.regs,
			})
		}

		value := knownByte{}
		if ins.op.Addressing == cpu6502.ImmediateAddressing {
			value = fullyKnown(byte(ins.operand))
		}

		path.regs = ins.applyRegisters(path.regs, value)
		path.pc = next
	}

	return false
}

func (ex *mappingExplorer) inlineReaderPrefix(state mapper.Snapshot, start uint16) (byte, uint16, bool) {
	for offset := uint16(0); offset < jumpEngineMaxContextSize && start+offset >= start; {
		pc := start + offset
		ins, valid := readFlowInstruction(ex.mem, state, pc)
		if !valid || ins.op.Instruction.Unofficial {
			return 0, 0, false
		}
		if ins.op.Instruction.Name == cpu6502.NopName || ins.op.Addressing == cpu6502.ZeroPageAddressing &&
			(ins.op.Instruction.Name == cpu6502.StaName || ins.op.Instruction.Name == cpu6502.StxName ||
				ins.op.Instruction.Name == cpu6502.StyName) {

			offset += uint16(ins.size)
			continue
		}
		pointer, ok := ex.pulledReturnPointer(state, pc)

		return pointer, pc + 6, ok
	}

	return 0, 0, false
}

func (ex *mappingExplorer) pulledReturnPointer(state mapper.Snapshot, pc uint16) (byte, bool) {
	var data [6]byte
	for i := range data {
		address := pc + uint16(i)
		value, ok := ex.mem.ReadSnapshot(state, address)
		if address < pc || !ok {
			return 0, false
		}
		data[i] = value
	}

	return data[2], data[0] == opcodePla && data[1] == opcodeStaZeroPage && data[3] == opcodePla &&
		data[4] == opcodeStaZeroPage && data[5] == data[2]+1
}

func (ex *mappingExplorer) inlineReaderStep(state mapper.Snapshot, pc uint16) (flowInstruction, bool) {
	ins, ok := readFlowInstruction(ex.mem, state, pc)
	return ins, ok && plausibleMappedInstruction(ex.mem, ins) && !ins.writesRAM() && !ex.changesJumpMapping(ins) &&
		!cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(ins.op.Instruction.Name)
}
