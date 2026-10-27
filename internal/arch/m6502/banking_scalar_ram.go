package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// scalarRAMInputs requests RAM values before an operation consumes their references.
func (ins flowInstruction) scalarRAMInputs(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueInputs {
	left, operand, usesCarry := ins.scalarRAMUse(regs)
	var right, carry knownByte
	if operand {
		right = ins.value(mem, state, regs)
	}

	if usesCarry {
		carry = regs.carry
	}

	if ins.preservesScalarRAM(regs, right) {
		return valueInputs{}
	}
	var inputs valueInputs
	for _, value := range [3]knownByte{left, right, carry} {
		source := value.from.inputSource()
		if _, ram := source.ramAddress(); ram {
			inputs.add(source)
		}
	}

	return inputs
}

func (ins flowInstruction) scalarRAMUse(regs registers) (knownByte, bool, bool) {
	switch ins.op.Instruction.Name {
	case cpu6502.AdcName, cpu6502.SbcName:
		return regs.a, true, true
	case cpu6502.AndName, cpu6502.OraName, cpu6502.EorName, cpu6502.CmpName:
		return regs.a, true, false
	case cpu6502.CpxName:
		return regs.x, true, false
	case cpu6502.CpyName:
		return regs.y, true, false
	case cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName:
		return ins.shiftRAMUse(regs)
	case cpu6502.IncName, cpu6502.DecName:
		return knownByte{}, true, false
	case cpu6502.InxName, cpu6502.DexName:
		return regs.x, false, false
	case cpu6502.InyName, cpu6502.DeyName:
		return regs.y, false, false
	case cpu6502.BeqName, cpu6502.BneName, cpu6502.BplName, cpu6502.BmiName:
		return regs.nz, false, false
	case cpu6502.BccName, cpu6502.BcsName:
		return regs.carry, false, false
	default:
		return knownByte{}, false, false
	}
}

func (ins flowInstruction) shiftRAMUse(regs registers) (knownByte, bool, bool) {
	rotate := ins.op.Instruction.Name == cpu6502.RolName || ins.op.Instruction.Name == cpu6502.RorName
	if ins.op.Addressing == cpu6502.AccumulatorAddressing {
		return regs.a, false, rotate
	}

	return knownByte{}, true, rotate
}

func (ins flowInstruction) preservesScalarRAM(regs registers, value knownByte) bool {
	var result knownByte
	switch ins.op.Instruction.Name {
	case cpu6502.InxName, cpu6502.DexName:
		result = ins.applyRegisters(regs, value).x
	case cpu6502.InyName, cpu6502.DeyName:
		result = ins.applyRegisters(regs, value).y

	case cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName, cpu6502.IncName, cpu6502.DecName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			result = ins.applyRegisters(regs, value).a
		} else {
			result = ins.modifiedMemory(value, regs.carry)
		}

	default:
		return false
	}

	probe := registers{
		ram: ramConstants{
			sources: true,
		},
	}
	resolved := probe.resolve(result)

	return resolved.known() || resolved.from != noEntry
}
