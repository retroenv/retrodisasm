package m6502

import "github.com/retroenv/retrogolib/set"

const cpuInputVariantLimit = 8

type cpuInputs [3]knownByte

// widenCPUInputs bounds combinations of requested CPU input values. The first
// combinations keep separate analyses. Later combinations use unknown values
// for the requested registers. RAM inputs and unrequested registers stay intact.
func (ex *mappingExplorer) widenCPUInputs(key callKey) callKey {
	base := key
	base.registers.ram.values = ramValues{}
	values := cpuInputs{key.registers.a, key.registers.x, key.registers.y}
	base.registers.a = knownByte{}
	base.registers.x = knownByte{}
	base.registers.y = knownByte{}
	variants := ex.cpuVariants[base]
	if variants.Contains(values) {
		return key
	}
	if len(variants) >= cpuInputVariantLimit {
		if key.inputs&cpuDependency(entryA) != 0 {
			key.registers.a = knownByte{}
		}

		if key.inputs&cpuDependency(entryX) != 0 {
			key.registers.x = knownByte{}
		}

		if key.inputs&cpuDependency(entryY) != 0 {
			key.registers.y = knownByte{}
		}

		return key
	}
	if variants == nil {
		variants = set.New[cpuInputs]()
		if ex.cpuVariants == nil {
			ex.cpuVariants = make(map[callKey]set.Set[cpuInputs])
		}

		ex.cpuVariants[base] = variants
	}

	variants.Add(values)

	return key
}
