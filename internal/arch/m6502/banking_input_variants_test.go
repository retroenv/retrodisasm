package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestCallInputVariantsAreBounded(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x8000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.needs[0xe100] = cpuDependency(entryA)
	for value := range byte(32) {
		ex.callFrom(0xe100, returnSite{
			context:   rootContext,
			state:     mem.PowerOn(),
			pc:        0xe200,
			registers: registers{a: fullyKnown(value)},
		})
	}
	assert.Len(t, ex.functions[0xe100], cpuInputVariantLimit+2)
	callers := 0
	for _, id := range ex.functions[0xe100] {
		callers += len(ex.summaries[id].callers)
	}
	assert.Equal(t, 32, callers)
}

func TestCPUInputVariantsKeepRAMAndEntryReferences(t *testing.T) {
	ex := &mappingExplorer{}
	key := callKey{
		inputs: cpuDependency(entryA),
		entry:  callEntry{pc: 0xe100},
		registers: registers{
			x: knownByte{from: entryX},
			y: knownByte{from: entryY},
		},
	}
	key.registers.ram.write(0x27ff, fullyKnown(42))
	for value := range byte(cpuInputVariantLimit + 1) {
		key.registers.a = fullyKnown(value)
		result := ex.widenCPUInputs(key)
		want := key
		if value == cpuInputVariantLimit {
			want.registers.a = knownByte{mask: 0xf0}
		}
		assert.Equal(t, want, result)
	}
	key.registers.a = fullyKnown(0)
	assert.Equal(t, key, ex.widenCPUInputs(key))
	key.registers.a = fullyKnown(255)
	key.entry.speculative = true
	assert.Equal(t, key, ex.widenCPUInputs(key))
}

func TestCPUInputVariantsDoNotCountRAMChanges(t *testing.T) {
	ex := &mappingExplorer{}
	key := callKey{
		inputs:    cpuDependency(entryA),
		entry:     callEntry{pc: 0xe100},
		registers: registers{a: fullyKnown(1)},
	}
	for value := range byte(32) {
		key.registers.ram.write(0x838, fullyKnown(value))
		assert.Equal(t, key, ex.widenCPUInputs(key))
	}
}
