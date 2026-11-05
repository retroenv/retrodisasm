package m6502

import (
	"encoding/binary"
	"slices"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// jumpTableContext permits a dispatcher before its function entry. Only
// decoded instructions in the same context supply the local table source.
// The load/store pairs must supply the jump pointer. A control transfer
// ends the backward scan.
func (ar *Arch6502) jumpTableContext(address uint16, jump *offset.DisasmOffset) ([]*offset.DisasmOffset, []uint16) {
	if jump.Context <= address {
		return ar.jumpEngine.JumpContextInfo(address, jump)
	}
	instructions, addresses := ar.backwardJumpContext(address, jump.Context)
	if !ar.contextWritesJumpPointer(instructions, jump.Data) {
		return nil, nil
	}
	return instructions, addresses
}

func (ar *Arch6502) backwardJumpContext(address, context uint16) ([]*offset.DisasmOffset, []uint16) {
	return ar.previousInstructions(address, ar.backwardScanLimit(address, 0),
		func(_ uint16, info *offset.DisasmOffset) bool {
			return info.Context == context && localTableSource(info)
		})
}

// previousInstructions collects the decoded instructions before end in
// program order. The backward scan stops at lower or at the first
// instruction that keep rejects. keep receives the end of the instruction.
func (ar *Arch6502) previousInstructions(end, lower uint16,
	keep func(end uint16, info *offset.DisasmOffset) bool) ([]*offset.DisasmOffset, []uint16) {

	var instructions []*offset.DisasmOffset
	var addresses []uint16
	for end > lower {
		start, info := ar.previousCallInstruction(end, lower)
		if info == nil || !keep(end, info) {
			break
		}
		instructions = append(instructions, info)
		addresses = append(addresses, start)
		end = start
	}

	slices.Reverse(instructions)
	slices.Reverse(addresses)

	return instructions, addresses
}

// backwardScanLimit returns the lowest address of a backward scan from
// address. The scan stays in the code range, at or after context, and in
// the jump engine context size.
func (ar *Arch6502) backwardScanLimit(address, context uint16) uint16 {
	lower := max(ar.codeBaseAddress, context)
	if int(address)-int(lower) > jumpEngineMaxContextSize {
		lower = address - jumpEngineMaxContextSize
	}

	return lower
}

// contextWritesJumpPointer requires separate arrays or little-endian words.
func (ar *Arch6502) contextWritesJumpPointer(context []*offset.DisasmOffset, jump []byte) bool {
	if len(context) < 4 || len(jump) != 3 {
		return false
	}
	var code []byte
	for _, info := range context[len(context)-4:] {
		code = append(code, info.Data...)
	}

	pointer := binary.LittleEndian.Uint16(jump[1:])
	if _, ramPointer := ar.jumpPointerRAM(pointer); !ramPointer {
		return false
	}
	low, high, valid := pointerTableSources(code, pointer)
	if !valid {
		return false
	}
	if high > low && high-low == 1 {
		return true
	}
	_, split := splitTableRanges(low, high)

	return split
}

func localTableSource(info *offset.DisasmOffset) bool {
	ins := info.Opcode.Instruction()
	if ins.IsNil() || ins.Unofficial() || ins.IsCall() ||
		info.Opcode.Addressing() == int(cpu6502.RelativeAddressing) {

		return false
	}
	_, terminal := cpu6502.NotExecutingFollowingOpcodeInstructions[ins.Name()]

	return !terminal
}

// conditionalBranch reports whether the instruction is a branch that can
// continue at the next instruction.
func conditionalBranch(info *offset.DisasmOffset) bool {
	ins := info.Opcode.Instruction()

	return !ins.IsNil() && !ins.Unofficial() && ins.Name() != cpu6502.BraName &&
		info.Opcode.Addressing() == int(cpu6502.RelativeAddressing)
}
