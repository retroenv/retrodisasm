package m6502

import (
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
)

// followStackedIndirectCall checks a software call that pushes the address
// after JMP minus one. The high byte is pushed first, as RTS needs it.
// Other pushed addresses can be arguments and do not establish a continuation.
func (ar *Arch6502) followStackedIndirectCall(address uint16, jump *offset.DisasmOffset) {
	if int(address) < int(max(ar.codeBaseAddress, jump.Context))+6 ||
		int(address)+3 >= int(ar.LastCodeAddress()) {

		return
	}
	previous := address - 6
	var code []byte
	for _, size := range []int{2, 1, 2, 1} {
		info := ar.mapper.OffsetInfo(previous)
		if info == nil || info.Opcode == nil || len(info.Data) != size || info.IsType(program.CodeAsData) {
			return
		}
		code = append(code, info.Data...)
		previous += uint16(size)
	}
	target, known := rtsContinuationTarget(code)
	if known && target == address+3 {
		ar.dis.AddAddressToParse(target, target, address, nil, true)
	}
}
