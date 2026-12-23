package retroasm

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502/parameter"

// ParamConfig configures the instruction parameter string converter.
var ParamConfig = parameter.Config{
	ZeroPagePrefix: "",
	AbsolutePrefix: "",
	IndirectPrefix: "(",
	IndirectSuffix: ")",
}
