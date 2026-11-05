package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// TestCallerWordTable checks a caller that loads a jump pointer from a table
// of words for a helper that jumps through the pointer. The index must select
// complete words.
//
//nolint:funlen // The test table has one field on each line.
func TestCallerWordTable(t *testing.T) {
	const (
		bounded  = "bounded" // and #$F0, cmp #$81, bcs, three lsr, tay
		even     = "even"    // asl, tay
		odd      = "odd"     // asl, ora #1, tay
		unknown  = "unknown" // tay
		branched = "branch"  // a branch can skip the and #$FE before tay
	)
	for _, test := range []struct {
		name      string
		index     string
		loads     []byte
		push      bool
		highFirst bool
		want      bool
	}{
		{
			name:      "step with high byte first and push",
			index:     bounded,
			loads:     []byte{0xb9, 0, 0xe2, 0x85, 0xfb, 0xc8, 0xb9, 0, 0xe2, 0x85, 0xfa},
			push:      true,
			highFirst: true,
			want:      true,
		},
		{
			name:  "step after a bounded index",
			index: bounded,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfa, 0xc8, 0xb9, 0, 0xe2, 0x85, 0xfb},
			want:  true,
		},
		{
			name:  "step with X",
			index: even,
			loads: []byte{0xaa, 0xbd, 0, 0xe2, 0x85, 0xfa, 0xe8, 0xbd, 0, 0xe2, 0x85, 0xfb},
			want:  true,
		},
		{
			name:  "decrement from odd index",
			index: odd,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfb, 0x88, 0xb9, 0, 0xe2, 0x85, 0xfa},
			want:  true,
		},
		{
			name:  "adjacent arrays",
			index: even,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfa, 0xb9, 1, 0xe2, 0x85, 0xfb},
			want:  true,
		},
		{
			name:  "unknown index",
			index: unknown,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfa, 0xc8, 0xb9, 0, 0xe2, 0x85, 0xfb},
		},
		{
			name:  "odd index",
			index: odd,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfa, 0xc8, 0xb9, 0, 0xe2, 0x85, 0xfb},
		},
		{
			name:  "branch to index transfer",
			index: branched,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfa, 0xc8, 0xb9, 0, 0xe2, 0x85, 0xfb},
		},
		{
			name:  "two steps",
			index: even,
			loads: []byte{0xb9, 0, 0xe2, 0x85, 0xfa, 0xc8, 0xc8, 0xb9, 0, 0xe2, 0x85, 0xfb},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertCallerWordTable(t, test.index, test.loads, test.push, test.highFirst, test.want)
		})
	}
}

func assertCallerWordTable(t *testing.T, index string, loads []byte, push, highFirst, want bool) {
	t.Helper()
	cart, size := callerWordTableCartridge(index, loads, push, highFirst)
	dis := newNESTestProgram(t, cart)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[7]
	assert.Equal(t, "lda #$80", bank.Offsets[size-3].Code)
	for i := range 4 {
		info := bank.Offsets[0x300+i*16]
		assert.Equal(t, want, info.Code != "", "target %d", i)
		if want {
			assert.Equal(t, fmt.Sprintf("lda #$%02X", i), info.Code)
		}
	}
}

// callerWordTableCartridge returns the test cartridge and the size of the
// caller code at $E000. The table at $E200 holds four targets.
func callerWordTableCartridge(index string, loads []byte, push, highFirst bool) (*cartridge.Cartridge, int) {
	cart := newBankedCartridge(mmc2Mapper)
	body := append([]byte{}, loads...)
	if push {
		body = append(body, 0x8a, 0x48)
	}
	body = append(body, 0x20, 0x80, 0xe1)
	if push {
		body = append(body, 0x68, 0xaa)
	}

	code := []byte{0xa6, 0, 0xa5, 1}
	switch index {
	case "bounded":
		code = append(code, 0x29, 0xf0, 0xc9, 0x81, 0xb0, byte(4+len(body)), 0x4a, 0x4a, 0x4a, 0xa8)
	case "even":
		code = append(code, 0x0a, 0xa8)
	case "odd":
		code = append(code, 0x0a, 0x09, 1, 0xa8)
	case "unknown":
		code = append(code, 0xa8)
	case "branch":
		code = append(code, 0x0a, 0x90, 2, 0x29, 0xfe, 0xa8)
	}
	code = append(code, body...)
	code = append(code, 0xa9, 0x80, 0x40)
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0xe180:], []byte{0x6c, 0xfa, 0})

	for i := range 4 {
		target := 0xe300 + i*16
		word := []byte{byte(target), byte(target >> 8)}
		if highFirst {
			word[0], word[1] = word[1], word[0]
		}
		copy(cart.PRG[0xe200+i*2:], word)
		copy(cart.PRG[target:], []byte{0xa9, byte(i), 0x60})
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	return cart, len(code)
}
