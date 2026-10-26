package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
)

// recordParallelCallbackAssignment accepts two literal loads before their stores.
// The loads must use different registers and stay in the assignment context.
func (ar *Arch6502) recordParallelCallbackAssignment(address uint16, store *offset.DisasmOffset) {
	for _, size := range []int{2, 3} {
		prefix := 4 + size
		if int(address) < int(max(ar.codeBaseAddress, store.Context))+prefix {
			continue
		}
		code := ar.parallelCallbackBytes(address-uint16(prefix), size, store.Context)
		if len(code) != prefix || code[0] == code[2] {
			continue
		}
		for _, load := range []int{0, 2} {
			ordered := slices.Concat(code[load:load+2], code[4:], code[2-load:4-load], store.Data)
			first, value1, rest, ok := literalStore(ordered)
			if !ok {
				continue
			}
			second, value2, rest, ok := literalStore(rest)
			if !ok || len(rest) != 0 {
				continue
			}
			ar.addLiteralCallbackPair(first, second, value1, value2, address)
		}
	}
}

func (ar *Arch6502) parallelCallbackBytes(address uint16, storeSize int, context uint16) []byte {
	var code []byte
	for _, size := range []int{2, 2, storeSize} {
		info := ar.mapper.OffsetInfo(address)
		if info == nil || info.Opcode == nil || len(info.Data) != size ||
			info.Context != context || info.IsType(program.CodeAsData) {

			return nil
		}
		code = append(code, info.Data...)
		address += uint16(size)
	}

	return code
}
