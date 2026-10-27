package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestPartialWriteMaySelectAnotherBank(t *testing.T) {
	mem := newTestMapper(t, 111, 0x10000)
	assert.NoError(t, mem.SelectState(1))
	for _, test := range []struct {
		address uint16
		value   byte
		mask    byte
		want    bool
	}{
		{
			address: 0x5000,
			value:   1,
			mask:    0xff,
		},
		{
			address: 0x5000,
			mask:    0xff,
			want:    true,
		},
		{
			address: 0x5000,
			value:   0xf1,
			mask:    0x0f,
		},
		{
			address: 0x5000,
			mask:    0xf0,
			want:    true,
		},
		{
			address: 0x5000,
			want:    true,
		},
		{
			address: 0x6000,
		},
	} {
		assert.Equal(t, test.want, mem.WriteMaySelectOtherBank(test.address, test.value, test.mask, 0x8000))
	}
	fixed := newTestMapper(t, 9, 0x10000)
	assert.False(t, fixed.WriteMaySelectOtherBank(0xa000, 0, 0, 0xe000))
}
