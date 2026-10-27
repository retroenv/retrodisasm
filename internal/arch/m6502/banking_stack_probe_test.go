package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGuessedCodeRejectsUnreturnedStatusByte(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		want bool
	}{
		{name: "status remains above return address", code: []byte{0x08, 0xa2, 2, 0x8e, 0x6f, 0x62, 0xa9, 3, 0x60}},
		{name: "status remains after a temporary push", code: []byte{0x08, 0x48, 0x68, 0x60}},
		{name: "restored status", code: []byte{0x08, 0x28, 0x60}, want: true},
		{name: "computed return keeps data pushes", code: []byte{0x48, 0x60}, want: true},
		{name: "call can change the stack", code: []byte{0x08, 0x20, 0, 0xc3, 0x60}, want: true},
		{name: "branch can restore status", code: []byte{0x08, 0xd0, 1, 0x28, 0x60}, want: true},
		{name: "stack pointer can be changed", code: []byte{0x08, 0x9a, 0x60}, want: true},
		{name: "stack address can be written", code: []byte{0x08, 0x8d, 1, 1, 0x60}, want: true},
		{name: "stack byte can be modified", code: []byte{0x08, 0xee, 1, 1, 0x60}, want: true},
		{name: "accumulator shift does not pop status", code: []byte{0x08, 0x0a, 0x60}},
		{name: "zero page write does not pop status", code: []byte{0x08, 0x85, 0x10, 0x60}},
		{name: "return frame can be consumed", code: []byte{0x68, 0x08, 0x60}, want: true},
		{name: "interrupt return can use status", code: []byte{0x08, 0x40}, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xc200:], test.code)
			cart.PRG[0xc300] = 0x60
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Equal(t, test.want, ex.allowedTransferTarget(mem.PowerOn(), 0xc200, true))
			assert.Equal(t, test.want, ex.plausibleCode(mem.PowerOn(), 0xc200))
			assert.True(t, ex.allowedTransferTarget(mem.PowerOn(), 0xc200, false))
			hinted := newMappingExplorer(mem, mapper.ExplorationHints{
				CodeHint: targetCodeHint,
			}, false)
			assert.True(t, hinted.allowedTransferTarget(mem.PowerOn(), 0xc200, true))
			assert.True(t, hinted.plausibleCode(mem.PowerOn(), 0xc200))
		})
	}
}

func TestCodePrefixStackKeepsMirroredFrameWrites(t *testing.T) {
	stack := codePrefixStack{}
	for _, code := range [][]byte{{0x08}, {0x8d, 1, 9}, {0x60}} {
		ins, valid := decodeTableInstruction(code)
		assert.True(t, valid)
		assert.True(t, stack.accept(ins))
	}
	assert.True(t, stack.unknown)
}
