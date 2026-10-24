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
	lower := ar.codeBaseAddress
	if int(address)-int(lower) > jumpEngineMaxContextSize {
		lower = address - jumpEngineMaxContextSize
	}

	var instructions []*offset.DisasmOffset
	var addresses []uint16
	for address > lower {
		start, info := ar.previousCallInstruction(address, lower)
		if info == nil || info.Context != context || !localTableSource(info) {
			break
		}
		instructions = append(instructions, info)
		addresses = append(addresses, start)
		address = start
	}

	slices.Reverse(instructions)
	slices.Reverse(addresses)

	return instructions, addresses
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
	lowRAM, lowWritable := ar.callbackRAMAddress(pointer)
	highPointer := pointer&0xff00 | uint16(byte(pointer+1))
	highRAM, highWritable := ar.callbackRAMAddress(highPointer)
	if !lowWritable || !highWritable || lowRAM == highRAM {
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
