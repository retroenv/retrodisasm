package m6502

import "github.com/retroenv/retrodisasm/internal/program"

// AllowSpeculativeContinuation stops unproved paths before erased ROM tails.
// Explicit code hints and recorded starts can keep these instructions.
func (ar *Arch6502) AllowSpeculativeContinuation(address, from uint16) bool {
	if ar.mapper.ReadMemory(address) != erasedROMByte || ar.isKnownOpcode(address) || ar.isKnownOpcode(from) {
		return true
	}
	source := ar.mapper.OffsetInfo(from)
	if source != nil {
		entry := ar.mapper.OffsetInfo(source.Context)
		if entry != nil && entry.CodeHint == program.CodeOffset {
			return true
		}
	}

	return !ar.looksErasedTail(address)
}

func (ar *Arch6502) isKnownOpcode(address uint16) bool {
	info := ar.mapper.OffsetInfo(address)
	if info != nil && info.CodeHint == program.CodeOffset {
		return true
	}
	checker, ok := ar.dis.(codeEvidence)

	return ok && (checker.IsExecutedOpcode(address) || checker.IsKnownExploredOpcode(address))
}
