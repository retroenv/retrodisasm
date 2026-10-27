package m6502

import (
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// AllowSpeculativeBranch permits a deferred NZ branch after a CPU RAM read.
// A RAM byte can differ between calls of a guessed function. The target
// still uses the inferred-entry checks.
func (ar *Arch6502) AllowSpeculativeBranch(from uint16) bool {
	info := ar.mapper.OffsetInfo(from)
	if info == nil || info.Opcode == nil {
		return false
	}
	switch info.Opcode.Instruction().Name() {
	case cpu6502.BeqName, cpu6502.BneName, cpu6502.BmiName, cpu6502.BplName:
	default:
		return false
	}

	if ar.ramFlagLoad(from, info.Context, false) {
		return true
	}
	if from < prgStartAddress+2 {
		return false
	}
	mask := ar.flagSource(from-2, info.Context, 2)
	if mask == nil {
		return false
	}
	name := info.Opcode.Instruction().Name()
	negative := name == cpu6502.BmiName || name == cpu6502.BplName

	return maskedRAMFlagVaries(mask.Data[0], mask.Data[1], negative) && ar.ramFlagLoad(from-2, info.Context, true)
}

func (ar *Arch6502) ramFlagLoad(end, context uint16, accumulator bool) bool {
	for _, size := range []uint16{2, 3} {
		if end < prgStartAddress+size {
			continue
		}
		info := ar.flagSource(end-size, context, size)
		if info == nil {
			continue
		}
		switch info.Data[0] {
		case opcodeLdaZeroPage, opcodeLdaAbsolute:

		case opcodeLdxZeroPage, opcodeLdxAbsolute, opcodeLdyZeroPage, opcodeLdyAbsolute,
			opcodeBitZeroPage, opcodeBitAbsolute:

			if accumulator {
				continue
			}

		default:
			continue
		}

		address := uint16(info.Data[1])
		if size == 3 {
			address |= uint16(info.Data[2]) << 8
		}

		if address < 0x2000 {
			return true
		}
	}

	return false
}

func (ar *Arch6502) flagSource(address, context, size uint16) *offset.DisasmOffset {
	info := ar.mapper.OffsetInfo(address)
	if info == nil || info.Context != context || info.Code == "" || uint16(len(info.Data)) != size ||
		!info.IsType(program.CodeOffset) || info.IsType(program.CodeAsData) {

		return nil
	}
	return info
}

// maskedRAMFlagVaries excludes masks that make the branch flag constant.
func maskedRAMFlagVaries(operation, mask byte, negative bool) bool {
	if negative {
		mask &= 0x80
	}

	switch operation {
	case opcodeAndImmediate:
		return mask != 0
	case opcodeOraImmediate:
		return mask == 0
	case opcodeEorImmediate:
		return true
	default:
		return false
	}
}
