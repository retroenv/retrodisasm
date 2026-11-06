package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/set"
)

const cpuInputVariantLimit = 8

type cpuInputs [3]knownByte

type cpuInputVariants struct {
	values set.Set[cpuInputs]
	joined cpuInputs
}

// widenCallInputs keeps exact CPU selectors for short bank helpers. Short
// helpers that save the stack pointer and store X or Y in RAM also keep exact
// CPU inputs. An interrupt handler can continue at the stored address, and
// the analysis records an interrupt pointer only for a known stored value.
func (ex *mappingExplorer) widenCallInputs(key callKey, state mapper.Snapshot) callKey {
	// Read the helper in the caller's bank before entry state inheritance.
	helper := key.entry
	helper.state = state
	if ex.ramHelper(helper)&(bankInputHelper|stackSaveHelper) == 0 {
		key = ex.widenCPUInputs(key)
	}

	return ex.widenRAMInputs(key)
}

// widenCPUInputs bounds combinations of requested CPU input values. The first
// combinations keep separate analyses. Later combinations keep only the bits
// that all inputs share. The joined values can only lose known bits.
// RAM inputs and unrequested registers stay intact.
func (ex *mappingExplorer) widenCPUInputs(key callKey) callKey {
	base := key
	base.registers.ram.values = ramValues{}
	values := cpuInputs{key.registers.a, key.registers.x, key.registers.y}
	base.registers.a = knownByte{}
	base.registers.x = knownByte{}
	base.registers.y = knownByte{}
	variants := ex.cpuVariants[base]
	if variants == nil {
		variants = &cpuInputVariants{
			values: set.New[cpuInputs](),
			joined: values,
		}
		if ex.cpuVariants == nil {
			ex.cpuVariants = make(map[callKey]*cpuInputVariants)
		}

		ex.cpuVariants[base] = variants
	}

	if variants.values.Contains(values) {
		return key
	}
	for index, value := range values {
		variants.joined[index] = joinKnown(variants.joined[index], value)
	}

	if len(variants.values) >= cpuInputVariantLimit {
		if key.inputs&cpuDependency(entryA) != 0 {
			key.registers.a = variants.joined[0]
		}

		if key.inputs&cpuDependency(entryX) != 0 {
			key.registers.x = variants.joined[1]
		}

		if key.inputs&cpuDependency(entryY) != 0 {
			key.registers.y = variants.joined[2]
		}

		return key
	}

	variants.values.Add(values)

	return key
}
