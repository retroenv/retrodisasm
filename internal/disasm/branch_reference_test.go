package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestTableReferenceDoesNotReplaceInstructionOperand(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		want string
	}{
		{name: "zero-page instruction", code: []byte{0x66, 0x66, 0x60}, want: "ror z:_var_0066"},
		{name: "branch instruction", code: []byte{0xd0, 0xfe, 0x60}, want: "bne Reset"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				PRG: make([]byte, 0x8000),
				CHR: make([]byte, 0x2000),
			}
			code := make([]byte, 0x20)
			copy(code, test.code)
			code[0x10] = 0x60
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, code)
			// A previous table scan used the source bytes as a pointer.
			// The later code trace must keep the instruction's operand.
			dis.AddAddressToParse(0x8010, 0x8010, 0x8000, nil, true)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, test.want, app.PRG[0].Offsets[0].Code)
			assert.Equal(t, test.code[:2], app.PRG[0].Offsets[0].Data)
		})
	}
}
