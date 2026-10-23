package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCallerSplitJumpTable(t *testing.T) {
	for _, test := range []struct {
		name   string
		caller []byte
		helper []byte
	}{
		{
			name:   "pointer in RAM",
			caller: []byte{0xbd, 0, 0xe2, 0x8d, 0x38, 0x60, 0xbd, 4, 0xe2, 0x8d, 0x39, 0x60, 0xa0, 0},
			helper: []byte{0x6c, 0x38, 0x60},
		},
		{
			name:   "index changed after stores",
			caller: []byte{0xb9, 0, 0xe2, 0x8d, 0x38, 0x60, 0xb9, 4, 0xe2, 0x8d, 0x39, 0x60, 0xa0, 0},
			helper: []byte{0x6c, 0x38, 0x60},
		},
		{
			name:   "pointer in A and Y",
			caller: []byte{0xbd, 0, 0xe2, 0xbc, 4, 0xe2},
			helper: []byte{0x8d, 0x38, 0x60, 0x8c, 0x39, 0x60, 0x6c, 0x38, 0x60},
		},
		{
			name:   "pointer in X and A",
			caller: []byte{0xbe, 0, 0xe2, 0xb9, 4, 0xe2},
			helper: []byte{0x8e, 0x38, 0x60, 0x8d, 0x39, 0x60, 0x6c, 0x38, 0x60},
		},
		{
			name:   "transferred low byte",
			caller: []byte{0xbd, 0, 0xe2, 0xa8, 0xbd, 4, 0xe2},
			helper: []byte{0x8c, 0x38, 0x60, 0x8d, 0x39, 0x60, 0x6c, 0x38, 0x60},
		},
		{
			name:   "CPU RAM mirrors",
			caller: []byte{0xbd, 0, 0xe2, 0x8d, 0x38, 8, 0xbd, 4, 0xe2, 0x8d, 0x39, 8},
			helper: []byte{0x6c, 0x38, 0},
		},
		{
			name:   "page wrap",
			caller: []byte{0xbd, 0, 0xe2, 0x85, 0xff, 0xbd, 4, 0xe2, 0x85, 0},
			helper: []byte{0x6c, 0xff, 0},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertCallerSplitTable(t, test.caller, test.helper, true)
		})
	}
}

func TestCallerSplitJumpTableRejectsChangedSources(t *testing.T) {
	for _, test := range []struct {
		name   string
		caller []byte
		helper []byte
	}{
		{
			name:   "index changed between loads",
			caller: []byte{0xbd, 0, 0xe2, 0x8d, 0x38, 0x60, 0xe8, 0xbd, 4, 0xe2, 0x8d, 0x39, 0x60},
			helper: []byte{0x6c, 0x38, 0x60},
		},
		{
			name:   "register overwritten",
			caller: []byte{0xbd, 0, 0xe2, 0xbc, 4, 0xe2, 0xa9, 0},
			helper: []byte{0x8d, 0x38, 0x60, 0x8c, 0x39, 0x60, 0x6c, 0x38, 0x60},
		},
		{
			name:   "mapper write in helper",
			caller: []byte{0xbd, 0, 0xe2, 0xbc, 4, 0xe2},
			helper: []byte{0x8d, 0, 0xa0, 0x8d, 0x38, 0x60, 0x8c, 0x39, 0x60, 0x6c, 0x38, 0x60},
		},
		{
			name:   "helper returns",
			caller: []byte{0xbd, 0, 0xe2, 0xbc, 4, 0xe2},
			helper: []byte{0x60},
		},
		{
			name:   "helper writes the stack",
			caller: []byte{0xbd, 0, 0xe2, 0xbc, 4, 0xe2},
			helper: []byte{0x8d, 0, 1, 0x8d, 0x38, 0x60, 0x8c, 0x39, 0x60, 0x6c, 0x38, 0x60},
		},
		{
			name:   "pointer in the stack",
			caller: []byte{0xbd, 0, 0xe2, 0x8d, 0xff, 1, 0xbd, 4, 0xe2, 0x8d, 0, 1},
			helper: []byte{0x6c, 0xff, 1},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertCallerSplitTable(t, test.caller, test.helper, false)
		})
	}
}

func assertCallerSplitTable(t *testing.T, caller, helper []byte, want bool) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	code := append([]byte{0xa6, 0, 0xa4, 1}, caller...)
	code = append(code, 0x20, 0x80, 0xe1, 0xa9, 0x80, 0x40)
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0xe180:], helper)
	copy(cart.PRG[0xe200:], []byte{0, 0x10, 0x20, 0x30, 0xe3, 0xe3, 0xe3, 0xe3})
	for i := range 4 {
		copy(cart.PRG[0xe300+i*16:], []byte{0xa9, byte(i), 0x60})
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[7]
	assert.Equal(t, "lda #$80", bank.Offsets[len(code)-3].Code)
	assert.False(t, bank.Offsets[len(code)-3].IsType(program.FunctionReference|program.JumpTable))
	for i := range 4 {
		info := bank.Offsets[0x300+i*16]
		assert.Equal(t, want, info.Code != "")
		if want {
			assert.Equal(t, fmt.Sprintf("lda #$%02X", i), info.Code)
		}
	}
}
