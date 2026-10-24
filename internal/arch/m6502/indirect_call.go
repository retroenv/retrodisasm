package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// followStackedIndirectCall checks a software call that pushes the address
// after JMP minus one. The high byte is pushed first, as RTS needs it.
// Other pushed addresses can be arguments and do not establish a continuation.
// Register preparation can follow either complete load/push pair. The result
// is the first load address and whether the software call was found.
func (ar *Arch6502) followStackedIndirectCall(address uint16, jump *offset.DisasmOffset) (uint16, bool) {
	if int(address) < int(max(ar.codeBaseAddress, jump.Context))+6 ||
		int(address)+3 >= int(ar.LastCodeAddress()) {

		return 0, false
	}
	lower := max(ar.codeBaseAddress, jump.Context)
	if int(address)-int(lower) > jumpEngineMaxContextSize {
		lower = address - jumpEngineMaxContextSize
	}

	lowStart, low, known := ar.previousLiteralPush(address, lower)
	if !known {
		return 0, false
	}
	highStart, high, known := ar.previousLiteralPush(lowStart, lower)
	target := (uint16(high)<<8 | uint16(low)) + 1
	if known && target == address+3 {
		ar.dis.AddAddressToParse(target, target, address, nil, true)
		return highStart, true
	}
	return 0, false
}

func (ar *Arch6502) previousLiteralPush(end, lower uint16) (uint16, byte, bool) {
	for end > lower {
		address, info := ar.previousCallInstruction(end, lower)
		if info == nil {
			return 0, 0, false
		}
		if info.Data[0] == 0x48 {
			start, load := ar.previousCallInstruction(address, lower)
			if load != nil && len(load.Data) == 2 && load.Data[0] == 0xa9 {
				return start, load.Data[1], true
			}
			return 0, 0, false
		}
		if !preservesStackedCall(cpu6502.Opcodes[info.Data[0]]) {
			return 0, 0, false
		}
		end = address
	}

	return 0, 0, false
}

func (ar *Arch6502) previousCallInstruction(end, lower uint16) (uint16, *offset.DisasmOffset) {
	for size := 1; size <= cpu6502.MaxOpcodeSize && int(end) >= int(lower)+size; size++ {
		address := end - uint16(size)
		info := ar.mapper.OffsetInfo(address)
		if info != nil && info.Opcode != nil && len(info.Data) == size && !info.IsType(program.CodeAsData) {
			return address, info
		}
	}

	return 0, nil
}

// stackedCallKeepsPointer excludes pointer bytes that the return-address
// pushes can replace. CPU RAM mirrors refer to the same stack bytes.
func stackedCallKeepsPointer(code []byte) bool {
	if len(code) != 3 || code[0] != 0x6c {
		return false
	}
	pointer := binary.LittleEndian.Uint16(code[1:])
	for _, address := range []uint16{pointer, pointer&0xff00 | uint16(byte(pointer+1))} {
		if address < 0x2000 && address&0x7ff >= 0x100 && address&0x7ff < 0x200 {
			return false
		}
	}

	return true
}

// preservesStackedCall permits only instructions that leave both the return
// stack and the stored jump pointer unchanged. Accumulator shifts are safe.
func preservesStackedCall(opcode cpu6502.Opcode) bool {
	if opcode.Instruction == nil || isUnofficialInstruction(opcode.Instruction) ||
		opcode.Addressing == cpu6502.RelativeAddressing {

		return false
	}
	ins := flowInstruction{
		op: opcode,
	}
	if ins.writesRAM() {
		return false
	}
	switch opcode.Instruction.Name {
	case cpu6502.PhaName, cpu6502.PhpName, cpu6502.PlaName, cpu6502.PlpName, cpu6502.TxsName,
		cpu6502.JmpName, cpu6502.JsrName, cpu6502.RtsName, cpu6502.RtiName, cpu6502.BrkName:
		return false
	}

	return true
}
