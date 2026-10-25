package m6502

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestLooksErasedTail(t *testing.T) {
	for _, test := range []struct {
		name    string
		address uint16
		start   int
		end     int
		want    bool
	}{
		{
			name:    "one page before window boundary",
			address: 0x9f00,
			start:   0x1f00,
			end:     0x2000,
			want:    true,
		},
		{
			name:    "less than one page",
			address: 0x9f01,
			start:   0x1f01,
			end:     0x2000,
		},
		{
			name:    "nonuniform tail",
			address: 0x9f00,
			start:   0x1f00,
			end:     0x1fff,
		},
		{
			name:    "window start",
			address: 0xa000,
			start:   0x2000,
			end:     0x4000,
			want:    true,
		},
		{
			name:    "interrupt vectors are excluded",
			address: 0xfefa,
			start:   0x7efa,
			end:     0x7ffa,
			want:    true,
		},
		{
			name:    "interrupt vector address",
			address: 0xfffa,
			start:   0x7ffa,
			end:     0x8000,
		},
		{
			name:    "below PRG",
			address: 0x7fff,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ar := erasedTailTestArch(t, test.start, test.end)
			assert.Equal(t, test.want, ar.looksErasedTail(test.address))
		})
	}
}

func erasedTailTestArch(t *testing.T, start, end int) *Arch6502 {
	t.Helper()
	cart := &cartridge.Cartridge{
		PRG: make([]byte, 0x8000),
	}
	copy(cart.PRG[start:end], bytes.Repeat([]byte{0xff}, end-start))
	ar := &Arch6502{}
	mem, err := mapper.New(ar, cart)
	assert.NoError(t, err)
	ar.mapper = mem

	return ar
}
