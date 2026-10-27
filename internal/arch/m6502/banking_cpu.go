package m6502

import (
	"iter"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type registerEqualities uint8

const (
	noEntry valueSource = iota
	entryA
	entryX
	entryY
)

const (
	equalAX registerEqualities = 1 << iota
	equalAY
	equalXY
)

// knownByte is a register or memory value. Only the bits that are set in mask
// have a known value, the other bits of value are clear. An unknown value with
// from set refers to an entry value or an input of a computed value.
// The callers supply the required input values.
type knownByte struct {
	value byte
	mask  byte
	from  valueSource
}

// registers tracks the values of the CPU registers along one control-flow
// path. The N and Z flags are the flags of the value nz.
type registers struct {
	a, x, y   knownByte
	nz        knownByte
	carry     knownByte
	condition branchCondition
	equal     registerEqualities
	ram       ramConstants
	stack     stackConstants
}

// flowInstruction is a decoded instruction with its operand, read from a mapper state.
type flowInstruction struct {
	op      cpu6502.Opcode
	operand uint16
	size    int
}

// known reports whether all bits of the value are known.
func (b knownByte) known() bool {
	return b.mask == 0xff
}

// add returns the sum of a value and a constant. The sum of an unknown value
// is not equal to an entry value.
func (b knownByte) add(delta byte) knownByte {
	if !b.known() {
		result := b.addKnownBits(delta)
		result.from = b.from.computed(unaryAdd, delta)

		return result
	}
	b.value += delta
	return b
}

// possibleValues yields each byte value that matches the known bits.
func (b knownByte) possibleValues() iter.Seq[byte] {
	return func(yield func(byte) bool) {
		for value := range 256 {
			if byte(value)&b.mask == b.value && !yield(byte(value)) {
				return
			}
		}
	}
}

func (ins flowInstruction) store(regs registers) (uint16, knownByte, bool) {
	var value knownByte

	switch ins.op.Instruction.Name {
	case cpu6502.StaName:
		value = regs.a
	case cpu6502.StxName:
		value = regs.x
	case cpu6502.StyName:
		value = regs.y
	default:
		return 0, knownByte{}, false
	}

	address, known := ins.address(regs)

	return address, value, known
}

func (ins flowInstruction) address(regs registers) (uint16, bool) {
	switch ins.op.Addressing {
	case cpu6502.AbsoluteAddressing, cpu6502.ZeroPageAddressing:
		return ins.operand, true
	case cpu6502.AbsoluteXAddressing:
		return ins.operand + uint16(regs.x.value), regs.x.known()
	case cpu6502.AbsoluteYAddressing:
		return ins.operand + uint16(regs.y.value), regs.y.known()
	case cpu6502.ZeroPageXAddressing:
		return uint16(byte(ins.operand) + regs.x.value), regs.x.known()
	case cpu6502.ZeroPageYAddressing:
		return uint16(byte(ins.operand) + regs.y.value), regs.y.known()
	case cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
		return ins.indirectAddress(regs)
	default:
		return 0, false
	}
}

func (ins flowInstruction) apply(mem *mapper.Mapper, state mapper.Snapshot, regs registers) registers {
	if ins.op.Instruction.Unofficial {
		return registers{
			ram:   unknownRAM(),
			stack: unknownStack(),
		}
	}
	value := ins.value(mem, state, regs)
	before := regs
	regs = ins.applyRegisters(regs, value)
	regs.nz = ins.flagValue(before, regs, value)
	regs.carry = ins.carryValue(before, value)
	regs.ram = ins.applyRAM(mem, state, before)
	regs.stack = ins.applyStack(before)
	if ins.op.Addressing != cpu6502.RelativeAddressing {
		regs.condition = branchUnknown
	}

	return normalizeRegisters(regs)
}

func (ins flowInstruction) applyRegisters(regs registers, value knownByte) registers {
	regs.equal = ins.registerEqualities(regs.equal)
	switch ins.op.Instruction.Name {
	case cpu6502.LdaName:
		regs.a = value
	case cpu6502.LdxName:
		regs.x = value
	case cpu6502.LdyName:
		regs.y = value
	case cpu6502.TaxName:
		regs.x = regs.a
	case cpu6502.TayName:
		regs.y = regs.a
	case cpu6502.TxaName:
		regs.a = regs.x
	case cpu6502.TyaName:
		regs.a = regs.y
	case cpu6502.InxName:
		regs.x = regs.x.add(1)
	case cpu6502.DexName:
		regs.x = regs.x.add(0xff)
	case cpu6502.InyName:
		regs.y = regs.y.add(1)
	case cpu6502.DeyName:
		regs.y = regs.y.add(0xff)
	default:
		regs = ins.applyAccumulator(regs, value)
	}

	return regs
}

// flagValue returns the value that sets the N and Z flags after the
// instruction. The flags are unknown after instructions that the exploration
// does not model.
func (ins flowInstruction) flagValue(before, after registers, value knownByte) knownByte {
	switch ins.op.Instruction.Name {
	case cpu6502.LdaName, cpu6502.TxaName, cpu6502.TyaName, cpu6502.AndName, cpu6502.OraName,
		cpu6502.EorName, cpu6502.AdcName, cpu6502.SbcName, cpu6502.PlaName:
		return after.a

	case cpu6502.LsrName, cpu6502.AslName, cpu6502.RolName, cpu6502.RorName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			return after.a
		}
		return ins.modifiedMemory(value, before.carry)

	case cpu6502.IncName, cpu6502.DecName:
		return ins.modifiedMemory(value, before.carry)

	case cpu6502.LdxName, cpu6502.TaxName, cpu6502.InxName, cpu6502.DexName, cpu6502.TsxName:
		return after.x
	case cpu6502.LdyName, cpu6502.TayName, cpu6502.InyName, cpu6502.DeyName:
		return after.y

	case cpu6502.CmpName:
		return compareKnown(before.a, value)
	case cpu6502.CpxName:
		return compareKnown(before.x, value)
	case cpu6502.CpyName:
		return compareKnown(before.y, value)

	case cpu6502.StaName, cpu6502.StxName, cpu6502.StyName, cpu6502.TxsName, cpu6502.PhaName,
		cpu6502.PhpName, cpu6502.ClcName, cpu6502.SecName, cpu6502.CliName, cpu6502.SeiName,
		cpu6502.CldName, cpu6502.SedName, cpu6502.ClvName, cpu6502.NopName:
		if !ins.op.Instruction.Unofficial {
			return before.nz
		}
	}

	if ins.op.Addressing == cpu6502.RelativeAddressing {
		return before.nz
	}
	return knownByte{}
}

func (ins flowInstruction) applyAccumulator(regs registers, value knownByte) registers {
	switch ins.op.Instruction.Name {
	case cpu6502.AndName:
		regs.a = andKnown(regs.a, value)
	case cpu6502.OraName:
		regs.a = orKnown(regs.a, value)

	case cpu6502.EorName:
		regs.a = knownByte{
			value: regs.a.value ^ value.value,
			mask:  regs.a.mask & value.mask,
		}

	case cpu6502.LsrName, cpu6502.AslName:
		regs.a = ins.shiftAccumulator(regs.a)
	case cpu6502.AdcName, cpu6502.SbcName:
		regs.a, _ = addKnown(regs.a, value, regs.carry, ins.op.Instruction.Name == cpu6502.SbcName)
	case cpu6502.PlaName:
		regs.a = regs.stack.peek()

	case cpu6502.RolName, cpu6502.RorName:
		if ins.op.Addressing == cpu6502.AccumulatorAddressing {
			regs.a = rotateKnown(regs.a, regs.carry, ins.op.Instruction.Name == cpu6502.RolName)
		}

	case cpu6502.TsxName:
		regs.x = knownByte{}

	default:
		if ins.op.Instruction.Unofficial {
			return registers{}
		}
	}

	return regs
}

func (ins flowInstruction) value(mem *mapper.Mapper, state mapper.Snapshot, regs registers) knownByte {
	if ins.op.Addressing == cpu6502.ImmediateAddressing {
		return fullyKnown(byte(ins.operand))
	}

	address, known := ins.address(regs)
	if !known {
		return knownByte{
			from: ins.indexedValueSource(mem, state, regs),
		}
	}

	return regs.readMemory(mem, state, address)
}

func (ins flowInstruction) shiftAccumulator(value knownByte) knownByte {
	if ins.op.Addressing != cpu6502.AccumulatorAddressing {
		return value
	}

	if ins.op.Instruction.Name == cpu6502.LsrName {
		return value.shift(unaryRight, 1)
	}

	return value.shift(unaryLeft, 1)
}

// resolve replaces a reference to an entry value with the caller's value.
func (regs registers) resolve(value knownByte) knownByte {
	if value.from.isUnary() {
		return regs.resolveUnary(value.from)
	}
	if value.from&derivedInput != 0 {
		return knownByte{}
	}
	if value.from&indexedRAMSource != 0 {
		return regs.resolveIndexedRAM(value.from)
	}
	if address, ok := value.from.ramAddress(); ok {
		return regs.ram.readInput(address)
	}
	switch value.from {
	case entryA:
		return regs.a
	case entryX:
		return regs.x
	case entryY:
		return regs.y
	default:
		return value
	}
}

// compareKnown returns the difference of a comparison. The N and Z flags of
// the difference are the flags of the comparison.
func compareKnown(register, value knownByte) knownByte {
	if !register.known() || !value.known() {
		return knownByte{
			from: comparisonDependency(register, value),
		}
	}
	return fullyKnown(register.value - value.value)
}

// branchTaken reports whether a branch on the N, Z, or C flag is taken. The
// boolean known is false if the flag is unknown or the branch tests another
// flag.
func branchTaken(name string, nz, carry knownByte) (taken, known bool) {
	switch name {
	case cpu6502.BccName, cpu6502.BcsName:
		if carry.mask&1 == 0 {
			return false, false
		}
		return (carry.value&1 != 0) == (name == cpu6502.BcsName), true

	case cpu6502.BplName, cpu6502.BmiName:
		if nz.mask&0x80 == 0 {
			return false, false
		}
		negative := nz.value&0x80 != 0
		return negative == (name == cpu6502.BmiName), true

	case cpu6502.BeqName, cpu6502.BneName:
		var zero bool
		switch {
		case nz.value&nz.mask != 0:
			zero = false
		case nz.known():
			zero = true
		default:
			return false, false
		}

		return zero == (name == cpu6502.BeqName), true
	}

	return false, false
}

func readFlowInstruction(mem *mapper.Mapper, state mapper.Snapshot, address uint16) (flowInstruction, bool) {
	code, ok := mem.ReadSnapshot(state, address)

	op := cpu6502.Opcodes[code]
	if !ok || op.Instruction == nil {
		return flowInstruction{}, false
	}

	ins := flowInstruction{
		op:   op,
		size: flowInstructionSize(op),
	}

	if int(address)+ins.size > cpu6502.InterruptVectorStartAddress {
		return flowInstruction{}, false
	}

	for i := 1; i < ins.size; i++ {
		value, valid := mem.ReadSnapshot(state, address+uint16(i))
		if !valid {
			return flowInstruction{}, false
		}
		ins.operand |= uint16(value) << (8 * (i - 1))
	}

	return ins, true
}

func flowInstructionSize(op cpu6502.Opcode) int {
	switch op.Addressing {
	case cpu6502.ImpliedAddressing, cpu6502.AccumulatorAddressing:
		return 1
	case cpu6502.AbsoluteAddressing, cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing, cpu6502.IndirectAddressing:
		return 3
	default:
		return 2
	}
}

// fullyKnown returns a value with all bits known.
func fullyKnown(value byte) knownByte {
	return knownByte{
		value: value,
		mask:  0xff,
	}
}

// inheritRegisters returns the registers at the entry of a function that
// depends on the needed registers. The other registers hold the value of the
// caller. The dependency holds the entry registers of the caller that a
// needed register is equal to.
func inheritRegisters(caller registers, needs dependency) (registers, dependency) {
	var missing dependency
	inherit := func(value knownByte, register valueSource) knownByte {
		if needs&cpuDependency(register) == 0 {
			return knownByte{
				from: register,
			}
		}
		if value.from != noEntry {
			missing |= cpuDependency(value.from)
		}

		return value
	}

	return registers{
		a:     inherit(caller.a, entryA),
		x:     inherit(caller.x, entryX),
		y:     inherit(caller.y, entryY),
		equal: caller.equal.forInputs(needs),
	}, missing
}

// composeRegisters resolves function results in the caller. Entry references
// and scalar expressions use the values at the call.
func composeRegisters(caller, exit registers) registers {
	returnedRAM := exit.ram
	for address, value := range exit.ram.values.entries() {
		if value.from != noEntry {
			returnedRAM.write(address, caller.resolve(value))
		}
	}

	returnedRAM.written = exit.ram.written

	return registers{
		a:     caller.resolve(exit.a),
		x:     caller.resolve(exit.x),
		y:     caller.resolve(exit.y),
		nz:    caller.resolve(exit.nz),
		carry: caller.resolve(exit.carry),
		equal: exit.returnEqualities(caller),
		ram:   caller.ram.afterCall(returnedRAM),
		stack: caller.stack.afterCall(exit.stack),
	}
}

// andKnown returns the bitwise and. A known zero bit in one input gives a
// known zero bit.
func andKnown(left, right knownByte) knownByte {
	return knownByte{
		value: left.value & right.value,
		mask:  left.mask&right.mask | left.mask&^left.value | right.mask&^right.value,
	}
}

// orKnown returns the bitwise or. A known one bit in one input gives a known
// one bit.
func orKnown(left, right knownByte) knownByte {
	if right == fullyKnown(0) {
		return left
	}
	if left == fullyKnown(0) {
		return right
	}
	return knownByte{
		value: left.value | right.value,
		mask:  left.mask&right.mask | left.mask&left.value | right.mask&right.value,
	}
}

// joinRegisters merges the registers of two paths and keeps the bits that are
// known and equal in both paths.
func joinRegisters(left, right registers) registers {
	return registers{
		a:         joinKnown(left.a, right.a),
		x:         joinKnown(left.x, right.x),
		y:         joinKnown(left.y, right.y),
		nz:        joinKnown(left.nz, right.nz),
		carry:     joinKnown(left.carry, right.carry),
		equal:     left.equal & right.equal,
		ram:       left.ram.join(right.ram),
		stack:     left.stack.join(right.stack),
		condition: left.condition.join(right.condition),
	}
}

func joinKnown(left, right knownByte) knownByte {
	if left == right {
		return left
	}
	mask := left.mask & right.mask &^ (left.value ^ right.value)
	return knownByte{
		value: left.value & mask,
		mask:  mask,
	}
}

func normalizeRegisters(regs registers) registers {
	regs.a.value &= regs.a.mask
	regs.x.value &= regs.x.mask
	regs.y.value &= regs.y.mask
	regs.nz.value &= regs.nz.mask

	return regs.resolveEqualValues()
}
