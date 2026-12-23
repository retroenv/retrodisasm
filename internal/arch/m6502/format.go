package m6502

import (
	"fmt"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// FormatBranchReference formats an instruction with a branch destination label.
func (ar *Arch6502) FormatBranchReference(offsetInfo *offset.DisasmOffset, label string) string {
	return offset.FormatBranchReference(offsetInfo, label)
}

// ApplyOperand uses a configured expression only when it matches the encoded operand.
func (ar *Arch6502) ApplyOperand(address uint16, info *offset.DisasmOffset, expression string, value uint16) error {
	if info.Opcode == nil || !info.IsType(program.CodeOffset) || len(info.Data) < 2 {
		return fmt.Errorf("operand hint at $%04X does not name an operand-bearing instruction", address)
	}
	mode := cpu6502.AddressingMode(info.Opcode.Addressing())
	decoded, ok := cpu6502.Decode(address, info.Data)
	if !ok || decoded.Op.Addressing != mode || decoded.Op.Size() != len(info.Data) {
		return fmt.Errorf("invalid operand at $%04X", address)
	}
	expected, ok := decoded.OperandValue()
	if !ok {
		return fmt.Errorf("missing operand at $%04X", address)
	}

	if value != expected {
		return fmt.Errorf("operand hint at $%04X evaluates to $%04X; ROM encodes $%04X", address, value, expected)
	}
	expression = assembler.FormatExpression(ar.options.Assembler, expression)
	formatted, err := ar.converter.Expression(mode, expression)
	if err != nil {
		return fmt.Errorf("formatting configured operand: %w", err)
	}
	info.Code = info.Opcode.Instruction().Name() + " " + formatted
	info.BranchingTo = ""

	return nil
}
