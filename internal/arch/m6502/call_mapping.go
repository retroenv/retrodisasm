package m6502

import (
	"iter"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// callPreparationLimit is the maximum number of instructions that the bank
// checks scan before a call.
const callPreparationLimit = 16

// CallSelectsOtherBank checks a literal mapper store before a call. Entries,
// calls, jumps, and unknown stores stop the check. The mapper must establish that
// the written value selects another physical bank at the target.
func (ar *Arch6502) CallSelectsOtherBank(from, target uint16) bool {
	checker, ok := ar.mapper.(mapperWriteChecker)
	if !ok {
		return false
	}
	for start, info := range ar.callPreparation(from) {
		op := cpu6502.Opcodes[info.Data[0]]
		switch op.Instruction.Name {
		case cpu6502.JsrName, cpu6502.JmpName, cpu6502.RtsName, cpu6502.RtiName, cpu6502.BrkName:
			return false
		}

		ins := flowInstruction{
			op: op,
		}
		if ins.writesRAM() {
			if stop, other := ar.storeSelectsOtherBank(checker, start, info, op, target); stop {
				return other
			}
		}
	}

	return false
}

// callPreparation yields the parsed instructions before from in reverse
// program order. The scan stops at a branch destination, at another code
// context, at an unofficial opcode, and after callPreparationLimit steps.
func (ar *Arch6502) callPreparation(from uint16) iter.Seq2[uint16, *offset.DisasmOffset] {
	return func(yield func(uint16, *offset.DisasmOffset) bool) {
		source := ar.mapper.OffsetInfo(from)
		if source == nil {
			return
		}
		for range callPreparationLimit {
			if ar.dis.IsBranchDestination(from) {
				return
			}
			start, info := ar.previousParsedInstruction(from)
			if info == nil || info.Context != source.Context {
				return
			}
			op := cpu6502.Opcodes[info.Data[0]]
			if op.Instruction == nil || op.Instruction.Unofficial || !yield(start, info) {
				return
			}
			from = start
		}
	}
}

func (ar *Arch6502) storeSelectsOtherBank(checker mapperWriteChecker, start uint16, info *offset.DisasmOffset,
	op cpu6502.Opcode, target uint16) (bool, bool) {

	switch op.Addressing {
	case cpu6502.ZeroPageAddressing, cpu6502.ZeroPageXAddressing, cpu6502.ZeroPageYAddressing:
		return false, false
	}

	if op.Addressing != cpu6502.AbsoluteAddressing || len(info.Data) != 3 {
		return true, false
	}
	address := uint16(info.Data[1]) | uint16(info.Data[2])<<8
	if !checker.IsRegister(address) {
		return false, false
	}
	value, known := ar.mapperStoreLiteral(start, info)

	return true, known && checker.WriteSelectsOtherBank(address, value, target)
}

func (ar *Arch6502) previousParsedInstruction(end uint16) (uint16, *offset.DisasmOffset) {
	for distance := uint16(1); distance <= cpu6502.MaxOpcodeSize && distance <= end; distance++ {
		info := ar.mapper.OffsetInfo(end - distance)
		if info != nil && info.Code != "" && len(info.Data) == int(distance) {
			return end - distance, info
		}
	}

	return 0, nil
}

func (ar *Arch6502) mapperStoreLiteral(address uint16, store *offset.DisasmOffset) (byte, bool) {
	if ar.dis.IsBranchDestination(address) {
		return 0, false
	}
	_, load := ar.previousParsedInstruction(address)
	if load == nil || len(load.Data) != 2 || load.Context != store.Context {
		return 0, false
	}
	switch store.Data[0] {
	case opcodeStaAbsolute:
		return load.Data[1], load.Data[0] == opcodeLdaImmediate
	case opcodeStxAbsolute:
		return load.Data[1], load.Data[0] == opcodeLdxImmediate
	case opcodeStyAbsolute:
		return load.Data[1], load.Data[0] == opcodeLdyImmediate
	}

	return 0, false
}

type mapperWriteChecker interface {
	IsRegister(address uint16) bool
	WriteSelectsOtherBank(address uint16, value byte, target uint16) bool
}
