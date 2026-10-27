package m6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// Input widening must keep bits that restrict indexed RAM writes.
func TestCPUInputFallbackKeepsCommonBits(t *testing.T) {
	ex := &mappingExplorer{}
	key := callKey{
		inputs: cpuDependency(entryA) | cpuDependency(entryX) | cpuDependency(entryY),
		entry:  callEntry{pc: 0xe100},
	}
	for value := range 256 {
		key.registers.a = fullyKnown(byte(value))
		key.registers.x = fullyKnown(byte(value % 4))
		key.registers.y = fullyKnown(7)
		result := ex.widenCPUInputs(key)
		assert.Equal(t, byte(0xfc), result.registers.x.mask&0xfc)
		assert.Equal(t, byte(0), result.registers.x.value&0xfc)
		assert.Equal(t, fullyKnown(7), result.registers.y)
	}
	key.registers.x = fullyKnown(4)
	result := ex.widenCPUInputs(key)
	assert.Equal(t, knownByte{mask: 0xf8}, result.registers.x)
	key.registers.x = knownByte{}
	result = ex.widenCPUInputs(key)
	assert.Equal(t, knownByte{}, result.registers.x)
	assert.Equal(t, fullyKnown(7), result.registers.y)
}
