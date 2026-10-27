package m6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestRAMValuesJoinAcrossPages(t *testing.T) {
	addresses := []uint16{0xff, 0x100, 0x1ff, 0x200, 0x7ff, 0x800, 0x1fff, 0x2000, 0x27ff}
	var left, right ramValues
	for _, address := range addresses {
		left.write(address, fullyKnown(0x41))
		right.write(address, fullyKnown(0x40))
	}
	right.write(0x100, knownByte{})
	right.write(0x200, fullyKnown(0x41))
	originalLeft := left
	originalRight := right
	joined := left.join(right)
	assert.Equal(t, joined, right.join(left))
	for _, address := range addresses {
		want := knownByte{
			value: 0x40,
			mask:  0xfe,
		}
		switch address {
		case 0x100:
			want = knownByte{}
		case 0x200:
			want = fullyKnown(0x41)
		}
		assert.Equal(t, want, joined.read(address))
	}
	assert.Equal(t, ramValues{}, joined.join(ramValues{}))
	assert.Equal(t, left, left.join(left))
	assert.Equal(t, joined, joined.join(left))
	assert.Equal(t, joined, left.join(joined))
	joined.write(0x2000, fullyKnown(0xff))
	assert.Equal(t, originalLeft, left)
	assert.Equal(t, originalRight, right)
	assert.Equal(t, fullyKnown(0x41), left.read(0x2000))
}

func BenchmarkRAMValuesJoin(b *testing.B) {
	var left, right ramValues
	for address := uint16(0); address < ramAddressCount; address += 17 {
		left.write(address, fullyKnown(0x41))
		right.write(address, fullyKnown(0x40))
	}
	subset := left.join(right)
	b.Run("equal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = left.join(left)
		}
	})
	b.Run("different", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = left.join(right)
		}
	})
	b.Run("left_subset", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = subset.join(left)
		}
	})
	b.Run("right_subset", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = left.join(subset)
		}
	})
}
