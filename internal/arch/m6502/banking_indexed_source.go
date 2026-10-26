package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

const (
	indexedRAMSource valueSource = 1 << 31
	indexedZeroPage  valueSource = 1 << 30
	indexedCPURAM    valueSource = 1 << 29
	sourceFieldMask  valueSource = 1<<14 - 1
	indexSourceShift             = 14
)

func (source valueSource) indexSource() valueSource {
	return source >> indexSourceShift & sourceFieldMask
}

func (source valueSource) indexMask() uint16 {
	if source&indexedZeroPage != 0 {
		return 0xff
	}
	if source&indexedCPURAM != 0 {
		return 0x7ff
	}
	return 0xffff
}

// indexedRAMSource defers a load when every possible byte is unchanged entry
// RAM. The index is requested only when the loaded value is needed later.
func (ins flowInstruction) indexedRAMSource(mem *mapper.Mapper, state mapper.Snapshot, regs registers) valueSource {
	if !regs.ram.sources {
		return noEntry
	}
	switch ins.op.Instruction.Name {
	case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
	default:
		return noEntry
	}

	index, wrap := ins.indexedSourceRegister(regs)
	if index.from < entryA || index.from >= entryRAM+ramAddressCount {
		return noEntry
	}
	base, access := memoryRAM(mem, state, ins.operand)
	if access&mapper.RAMRead == 0 {
		return noEntry
	}
	source := indexedRAMSource | wrap | valueSource(base) | index.from<<indexSourceShift
	mask := source.indexMask()
	for offset := range uint16(256) {
		address := ins.operand + offset
		if wrap == indexedZeroPage {
			address = uint16(byte(address))
		}

		physical, access := memoryRAM(mem, state, address)
		if access&mapper.RAMRead == 0 || physical != (base+offset)&mask || !regs.ram.missing(physical) {
			return noEntry
		}
	}

	return source
}

func (ins flowInstruction) indexedSourceRegister(regs registers) (knownByte, valueSource) {
	var index knownByte
	var wrap valueSource
	switch ins.op.Addressing {
	case cpu6502.AbsoluteXAddressing:
		index = regs.x
	case cpu6502.AbsoluteYAddressing:
		index = regs.y
	case cpu6502.ZeroPageXAddressing:
		return regs.x, indexedZeroPage
	case cpu6502.ZeroPageYAddressing:
		return regs.y, indexedZeroPage
	default:
		return knownByte{}, 0
	}

	if ins.operand < 0x2000 {
		wrap = indexedCPURAM
	}

	return index, wrap
}

func (regs registers) resolveIndexedRAM(source valueSource) knownByte {
	index := regs.resolve(knownByte{from: source.indexSource()})
	base := uint16(source & sourceFieldMask)
	mask := source.indexMask()
	if index.known() {
		return regs.ram.readInput((base + uint16(index.value)) & mask)
	}
	if index.from < entryA || index.from >= entryRAM+ramAddressCount {
		return knownByte{}
	}
	for offset := range uint16(256) {
		if !regs.ram.missing((base + offset) & mask) {
			return knownByte{}
		}
	}

	source &^= sourceFieldMask << indexSourceShift
	source |= index.from << indexSourceShift

	return knownByte{from: source}
}
