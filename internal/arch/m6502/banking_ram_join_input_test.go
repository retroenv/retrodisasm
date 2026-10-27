package m6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// RAM widening must keep saved pointers and common bits outside zero page.
func TestRAMInputFallbackKeepsCommonBits(t *testing.T) {
	ex := &mappingExplorer{
		ramVariants: make(map[callKey]*ramInputVariants),
	}
	key := callKey{
		entry: callEntry{
			pc:          0xe100,
			speculative: true,
		},
	}
	for value := range byte(8) {
		key.registers.ram.write(0x10, fullyKnown(value%4))
		key.registers.ram.write(0x79, fullyKnown(0x3c))
		key.registers.ram.write(0x7a, fullyKnown(0xe5))
		key.registers.ram.write(0x210, fullyKnown(7))
		key.registers.ram.write(0x27ff, fullyKnown(42))
		result := ex.widenRAMInputs(key)
		assert.Equal(t, fullyKnown(0x3c), result.registers.ram.read(0x79))
		assert.Equal(t, fullyKnown(0xe5), result.registers.ram.read(0x7a))
		assert.Equal(t, fullyKnown(7), result.registers.ram.read(0x210))
		assert.Equal(t, fullyKnown(42), result.registers.ram.read(0x27ff))
		assert.Equal(t, byte(0xfc), result.registers.ram.read(0x10).mask&0xfc)
	}
}
