package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

// resolveEqualValues supplies bits that are known in an equal register.
// A caller can supply one register while its equal register stays symbolic.
func (regs registers) resolveEqualValues() registers {
	switch regs.equal {
	case 0:
		return regs

	case equalAX:
		value := equalKnown(regs.a, regs.x)
		regs.a = value
		regs.x = value

	case equalAY:
		value := equalKnown(regs.a, regs.y)
		regs.a = value
		regs.y = value

	case equalXY:
		value := equalKnown(regs.x, regs.y)
		regs.x = value
		regs.y = value

	default:
		value := equalKnown(equalKnown(regs.a, regs.x), regs.y)
		regs.a = value
		regs.x = value
		regs.y = value
		regs.equal = equalAX | equalAY | equalXY
	}

	return regs
}

// registerEqualities keeps equal CPU values even when their bits are unknown.
// A transfer establishes equality. A write removes the relations of its
// destination. Joins keep only relations that hold on both paths.
func (ins flowInstruction) registerEqualities(equal registerEqualities) registerEqualities {
	switch ins.op.Instruction.Name {
	case cpu6502.TaxName:
		return equal.copyRegister(equalAY, equalAX, equalXY)
	case cpu6502.TayName:
		return equal.copyRegister(equalAX, equalAY, equalXY)
	case cpu6502.TxaName:
		return equal.copyRegister(equalXY, equalAX, equalAY)
	case cpu6502.TyaName:
		return equal.copyRegister(equalXY, equalAY, equalAX)

	case cpu6502.LdaName, cpu6502.PlaName, cpu6502.AndName, cpu6502.OraName, cpu6502.EorName,
		cpu6502.AdcName, cpu6502.SbcName:
		return equal &^ (equalAX | equalAY)

	case cpu6502.LdxName, cpu6502.TsxName, cpu6502.InxName, cpu6502.DexName:
		return equal &^ (equalAX | equalXY)
	case cpu6502.LdyName, cpu6502.InyName, cpu6502.DeyName:
		return equal &^ (equalAY | equalXY)

	case cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			return equal &^ (equalAX | equalAY)
		}
	}

	return equal
}

func (equal registerEqualities) copyRegister(keep, copied, implied registerEqualities) registerEqualities {
	result := equal&keep | copied
	if equal&keep != 0 {
		result |= implied
	}

	return result
}

// forInputs keeps caller relations only between requested CPU inputs.
// Other relations can be requested with the values that need them.
func (equal registerEqualities) forInputs(needs dependency) registerEqualities {
	var supplied registerEqualities
	if pair := cpuDependency(entryA) | cpuDependency(entryX); needs&pair == pair {
		supplied |= equalAX
	}

	if pair := cpuDependency(entryA) | cpuDependency(entryY); needs&pair == pair {
		supplied |= equalAY
	}

	if pair := cpuDependency(entryX) | cpuDependency(entryY); needs&pair == pair {
		supplied |= equalXY
	}

	return equal & supplied
}

// returnEqualities restores caller relations between unchanged entry values.
func (regs registers) returnEqualities(caller registers) registerEqualities {
	equal := regs.equal
	if caller.equal.sameEntry(regs.a.from, regs.x.from) {
		equal |= equalAX
	}

	if caller.equal.sameEntry(regs.a.from, regs.y.from) {
		equal |= equalAY
	}

	if caller.equal.sameEntry(regs.x.from, regs.y.from) {
		equal |= equalXY
	}

	return equal
}

func (equal registerEqualities) sameEntry(left, right valueSource) bool {
	if left&derivedInput != 0 || right&derivedInput != 0 || left.isUnary() || right.isUnary() {
		return false
	}
	if left == noEntry || right == noEntry {
		return false
	}
	if left == right {
		return true
	}
	if left > entryY || right > entryY {
		return false
	}
	switch uint8(1<<left) | uint8(1<<right) {
	case 1<<entryA | 1<<entryX:
		return equal&equalAX != 0
	case 1<<entryA | 1<<entryY:
		return equal&equalAY != 0
	case 1<<entryX | 1<<entryY:
		return equal&equalXY != 0
	default:
		return false
	}
}

func equalKnown(left, right knownByte) knownByte {
	value := knownByte{
		value: left.value | right.value,
		mask:  left.mask | right.mask,
		from:  left.from,
	}
	if value.known() {
		value.from = noEntry
	} else if value.from == noEntry {
		value.from = right.from
	}

	return value
}
