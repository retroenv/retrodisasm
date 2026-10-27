package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

//nolint:funlen // The test table has one field on each line.
func TestPreparedSplitTable(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		keep bool
	}{
		{
			name: "registers",
			code: []byte{0xa4, 0x1f, 0x4a, 0x29, 3},
			keep: true,
		},
		{
			name: "other RAM",
			code: []byte{0xa9, 3, 0x85, 0x1b, 0x8d, 0, 3},
			keep: true,
		},
		{
			name: "other RAM modify",
			code: []byte{0xe6, 0x1b},
			keep: true,
		},
		{
			name: "conditional",
			code: []byte{
				0xe4, 0x25, 0xd0, 7, 0xa5, 0x0b, 0x29, 3, 0x4c, 25, 0xe0,
				0xa9, 0, 0x85, 0x1b, 0xa4, 0x1f,
			},
			keep: true,
		},
		{
			name: "low write",
			code: []byte{0xa9, 0, 0x85, 0x19},
		},
		{
			name: "high write",
			code: []byte{0xa9, 0, 0x85, 0x1a},
		},
		{
			name: "mirror write",
			code: []byte{0x8d, 0x19, 8},
		},
		{
			name: "unknown index store",
			code: []byte{0x95, 0x10},
		},
		{
			name: "unknown pointer store",
			code: []byte{0x91, 0x10},
		},
		{
			name: "pointer modify",
			code: []byte{0xe6, 0x19},
		},
		{
			name: "hardware write",
			code: []byte{0x8d, 0, 0x20},
		},
		{
			name: "mapper write",
			code: []byte{0x8d, 0, 0xa0},
		},
		{
			name: "call",
			code: []byte{0x20, 0x80, 0xe1},
		},
		{
			name: "stack",
			code: []byte{0x48},
		},
		{
			name: "external branch",
			code: []byte{0xd0, 0x70},
		},
		{
			name: "branch into stores",
			code: []byte{0xd0, 0xf4},
		},
		{
			name: "branch into operand",
			code: []byte{0xd0, 1, 0xa9, 0},
		},
		{
			name: "indirect jump",
			code: []byte{0x6c, 0x1b, 0},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := newBankedCartridge(mmc2Mapper)
			// The conditional case has more than eleven instructions before
			// JMP. The pointer is complete before either preparation path.
			code := make([]byte, 0, 17+len(test.code))
			code = append(code, 0xa6, 0x10, 0xb1, 0x19, 0xbd, 0, 0xe2, 0x85, 0x19, 0xbd, 2, 0xe2, 0x85, 0x1a)
			code = append(code, test.code...)
			code = append(code, 0x6c, 0x19, 0)
			copy(cart.PRG[0xe000:], code)
			cart.PRG[0xe180] = 0x60
			copy(cart.PRG[0xe200:], []byte{0, 0x10, 0xe3, 0xe3})
			cart.PRG[0xe300] = 0x60
			cart.PRG[0xe310] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			dis := newNESTestProgram(t, cart)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			for _, target := range []int{0x300, 0x310} {
				assert.Equal(t, test.keep, app.PRG[7].Offsets[target].Code == "rts", fmt.Sprintf("target %04x", target))
			}
		})
	}
}
