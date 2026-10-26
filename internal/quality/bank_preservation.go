package quality

import (
	"bytes"

	"github.com/retroenv/retrodisasm/internal/program"
)

// PreservesDecodedBank reports whether after keeps each decoded instruction
// of before at the same physical location with the same bytes. The banks
// must cover the same ROM range. Their CPU origins can differ. Raw code does
// not count as decoded. This check does not prove a CPU origin is correct.
func PreservesDecodedBank(before, after *program.PRGBank) bool {
	if before.ROMOffset != after.ROMOffset || len(before.Offsets) != len(after.Offsets) {
		return false
	}
	for index, info := range before.Offsets {
		if !decodedBankInstruction(info) {
			continue
		}
		next := after.Offsets[index]
		if !decodedBankInstruction(next) || !bytes.Equal(info.Data, next.Data) {
			return false
		}
	}

	return true
}

func decodedBankInstruction(info program.Offset) bool {
	return len(info.Data) != 0 && info.Code != "" &&
		info.IsType(program.CodeOffset) && !info.IsType(program.CodeAsData)
}
