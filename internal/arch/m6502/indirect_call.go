package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
)

// followStackedIndirectCall checks a software call that pushes the address
// after JMP minus one. The high byte is pushed first, as RTS needs it.
// Other pushed addresses can be arguments and do not establish a continuation.
func (ar *Arch6502) followStackedIndirectCall(address uint16, jump *offset.DisasmOffset) bool {
	if int(address) < int(max(ar.codeBaseAddress, jump.Context))+6 ||
		int(address)+3 >= int(ar.LastCodeAddress()) {

		return false
	}
	previous := address - 6
	var code []byte
	for _, size := range []int{2, 1, 2, 1} {
		info := ar.mapper.OffsetInfo(previous)
		if info == nil || info.Opcode == nil || len(info.Data) != size || info.IsType(program.CodeAsData) {
			return false
		}
		code = append(code, info.Data...)
		previous += uint16(size)
	}
	target, known := rtsContinuationTarget(code)
	if known && target == address+3 {
		ar.dis.AddAddressToParse(target, target, address, nil, true)
		return true
	}
	return false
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
