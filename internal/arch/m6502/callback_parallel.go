package m6502

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/offset"
)

// recordParallelCallbackAssignment accepts two literal loads before their stores.
// The loads must use different registers and stay in the assignment context.
func (ar *Arch6502) recordParallelCallbackAssignment(address uint16, store *offset.DisasmOffset) {
	for _, size := range []int{2, 3} {
		_, code, ok := ar.precedingInstructions(address, store.Context, []int{2, 2, size},
			sequenceSameContext|sequenceNoCodeAsData)
		if !ok || code[0] == code[2] {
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
