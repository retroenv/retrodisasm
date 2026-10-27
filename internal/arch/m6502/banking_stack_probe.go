package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

type codePrefixStack struct {
	depth   int
	status  bool
	unknown bool
}

// accept rejects a straight RTS with one saved status byte above its
// return address. Calls, branches, and bank changes end the prefix check.
// Data pushes can form a computed return. A stack write or a new stack
// pointer makes the return frame unknown.
func (stack *codePrefixStack) accept(ins flowInstruction) bool {
	if ins.op.Instruction.Name == cpu6502.RtsName {
		return stack.unknown || stack.depth != 1 || !stack.status
	}

	switch ins.op.Instruction.Name {
	case cpu6502.PhpName:
		if stack.depth == 0 {
			stack.status = true
		}

		stack.depth++

	case cpu6502.PhaName:
		stack.depth++

	case cpu6502.PlaName, cpu6502.PlpName:
		stack.depth--
		if stack.depth == 0 {
			stack.status = false
		}

		if stack.depth < 0 {
			stack.unknown = true
		}

	case cpu6502.TxsName:
		stack.unknown = true

	default:
		if ins.mayWriteStack(registers{}) {
			stack.unknown = true
		}
	}

	return true
}
