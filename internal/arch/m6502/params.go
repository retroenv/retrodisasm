package m6502

import (
	"fmt"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes"
)

// ReadOpParam reads the opcode parameters after the first opcode byte
// and translates it into system specific types.
func (ar *Arch6502) ReadOpParam(addressing int, address uint16) (any, []byte, error) {
	value, data, err := cpu6502.AddressingMode(addressing).ReadOperand(address, ar.dis.ReadMemory)
	if err != nil {
		return nil, nil, fmt.Errorf("reading operand at $%04X: %w", address, err)
	}
	return value, data, nil
}

// ReadMemory reads a byte from memory using NES-specific memory mapping.
// In binary mode, all reads go through the mapper directly.
func (ar *Arch6502) ReadMemory(address uint16) (byte, error) {
	var value byte

	// In binary mode, always use mapper (no NES-specific memory mapping)
	if ar.options.Binary {
		value = ar.mapper.ReadMemory(address)
		return value, nil
	}

	switch {
	case address < 0x2000:
		value = ar.dis.Cart().CHR[address]

	case address >= nes.CodeBaseAddress:
		value = ar.mapper.ReadMemory(address)

	default:
		return 0, fmt.Errorf("invalid read from address #%04x", address)
	}

	return value, nil
}
