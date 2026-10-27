package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// valueSource identifies an entry value, an indexed RAM read, or a computed input.
type valueSource uint32

const entryRAM valueSource = entryY + 1

type valueInputs struct {
	cpu dependency
	ram ramInputs
}

// isInput reports whether the source is a CPU entry register or an entry RAM byte.
func (source valueSource) isInput() bool {
	return source >= entryA && source < entryRAM+ramAddressCount
}

func (source valueSource) ramAddress() (uint16, bool) {
	if source < entryRAM || source >= entryRAM+ramAddressCount {
		return 0, false
	}
	return uint16(source - entryRAM), true
}

func (inputs *valueInputs) add(source valueSource) {
	source = source.inputSource()
	if address, ok := source.ramAddress(); ok {
		inputs.ram.add(address)
	} else {
		inputs.cpu |= cpuDependency(source)
	}
}

func (ex *mappingExplorer) requireValueInput(loc flowLocation, source valueSource) bool {
	var inputs valueInputs
	inputs.add(source)

	return ex.requireValueInputs(loc, inputs)
}

// requireValueInputs requests the entry values before a use removes their source.
func (ex *mappingExplorer) requireValueInputs(loc flowLocation, inputs valueInputs) bool {
	if loc.context == rootContext || inputs == (valueInputs{}) {
		return false
	}
	if inputs.cpu != 0 {
		ex.depend(loc.context, inputs.cpu)
	}

	if inputs.ram != (ramInputs{}) {
		ex.dependRAM(loc.context, inputs.ram)
	}

	return true
}

// readInput keeps the source of an unknown byte until a later use needs it.
// A supplied or written unknown value cannot get another input request.
func (ram *ramConstants) readInput(address uint16) knownByte {
	value := ram.read(address)
	if ram.sources && value == (knownByte{}) && ram.missing(address) {
		value.from = entryRAM + valueSource(address)
	}

	return value
}

// indexedReadSource requests a RAM value used to locate another memory read.
func (ins flowInstruction) indexedReadSource(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueSource {
	if !ins.op.ReadsMemory(cpu6502.MemoryReadInstructions) {
		return noEntry
	}
	var index knownByte
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.ZeroPageXAddressing:
		index = regs.x
	case cpu6502.AbsoluteYAddressing, cpu6502.ZeroPageYAddressing:
		index = regs.y
	default:
		return noEntry
	}

	if index.from == noEntry || ins.indexedValueSource(mem, state, regs) != noEntry {
		return noEntry
	}
	for offset := range uint16(256) {
		address := ins.operand + offset
		if ins.op.Addressing == cpu6502.ZeroPageXAddressing || ins.op.Addressing == cpu6502.ZeroPageYAddressing {
			address = uint16(byte(address))
		}

		if _, access := memoryRAM(mem, state, address); access&mapper.RAMRead != 0 {
			return index.from
		}
	}

	return noEntry
}
