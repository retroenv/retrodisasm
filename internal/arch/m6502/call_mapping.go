package m6502

import (
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// CallSelectsOtherBank checks a literal mapper store before a call. Entries,
// calls, jumps, and unknown stores stop the check. The mapper must establish that
// the written value selects another physical bank at the target.
func (ar *Arch6502) CallSelectsOtherBank(from, target uint16) bool {
	checker, ok := ar.mapper.(mapperWriteChecker)
	source := ar.mapper.OffsetInfo(from)
	if !ok || source == nil {
		return false
	}
	context := source.Context
	for range 16 {
		if ar.dis.IsBranchDestination(from) {
			return false
		}
		start, info := ar.previousParsedInstruction(from)
		if info == nil || info.Context != context {
			return false
		}
		op := cpu6502.Opcodes[info.Data[0]]
		if op.Instruction == nil || op.Instruction.Unofficial {
			return false
		}
		switch op.Instruction.Name {
		case cpu6502.JsrName, cpu6502.JmpName, cpu6502.RtsName, cpu6502.RtiName, cpu6502.BrkName:
			return false
		}

		ins := flowInstruction{op: op}
		if ins.writesRAM() {
			if stop, other := ar.storeSelectsOtherBank(checker, start, info, op, target); stop {
				return other
			}
		}

		from = start
	}

	return false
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
	case 0x8d:
		return load.Data[1], load.Data[0] == 0xa9
	case 0x8e:
		return load.Data[1], load.Data[0] == 0xa2
	case 0x8c:
		return load.Data[1], load.Data[0] == 0xa0
	}

	return 0, false
}

type mapperWriteChecker interface {
	IsRegister(address uint16) bool
	WriteSelectsOtherBank(address uint16, value byte, target uint16) bool
}
