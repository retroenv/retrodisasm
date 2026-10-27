package m6502

import (
	"unique"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// clear marks every possible destination as written with an unknown value.
func (ram *ramConstants) clear(inputs ramInputs) ramConstants {
	return ram.mergeStore(inputs, knownByte{})
}

// mergeStore keeps bits that are equal before and after a possible store.
// Every possible destination is marked as written.
func (original *ramConstants) mergeStore(inputs ramInputs, value knownByte) ramConstants {
	ram := *original
	for index, handle := range ram.values.blocks() {
		mask := inputs.word(index)
		if mask == 0 {
			continue
		}
		block := handle.Value()
		for offset := range block {
			if mask&(uint64(1)<<offset) != 0 {
				block[offset] = joinKnown(block[offset], value)
			}
		}

		ram.values.setBlock(index, shareRAMBlock(block))
	}

	ram.written = ram.written.union(inputs)

	return ram
}

// unknownRAMWrite merges all addresses that an unknown index can reach.
// A store with no known pointer bits can reach all tracked RAM.
func (ins flowInstruction) unknownRAMWrite(mem *mapper.Mapper, state mapper.Snapshot, regs registers) ramConstants {
	_, value, _ := ins.store(regs)
	var writes ramInputs
	if ins.op.Addressing == cpu6502.ZeroPageXAddressing || ins.op.Addressing == cpu6502.ZeroPageYAddressing {
		writes = ins.zeroPageWriteInputs(regs)
		return regs.ram.mergeStore(writes, value)
	}
	start, end, known := ins.indexedWriteRange(regs)
	if !known {
		return regs.ram.mergeStore(allRAMInputs, value)
	}
	for _, mirror := range []uint32{0, 0x800, 0x1000, 0x1800, 0x10000} {
		first := max(start, mirror)
		last := min(end, mirror+0x800)
		if first < last {
			writes.addRange(uint16(first-mirror), uint16(last-mirror))
		}
	}

	writes = writes.union(unknownCartridgeWrites(mem, state, start, end))

	return regs.ram.mergeStore(writes, value)
}

// zeroPageWriteInputs includes only indexes that match the known bits.
// The indexed address wraps within zero page.
func (ins flowInstruction) zeroPageWriteInputs(regs registers) ramInputs {
	index := regs.x
	if ins.op.Addressing == cpu6502.ZeroPageYAddressing {
		index = regs.y
	}

	var writes ramInputs
	for value := range index.possibleValues() {
		writes.add(uint16(byte(ins.operand) + value))
	}

	return writes
}

// unknownCartridgeWrites includes RAM mirrors and excludes protected writes.
func unknownCartridgeWrites(mem *mapper.Mapper, state mapper.Snapshot, start, end uint32) ramInputs {
	var words ramInputBits
	for address := max(start, 0x6000); address < min(end, 0x8000); address++ {
		offset, access := memoryRAM(mem, state, uint16(address))
		if access&(mapper.RAMWrite|mapper.RAMUnknown) != 0 {
			words[offset/64] |= uint64(1) << (offset % 64)
		}
	}

	if words == (ramInputBits{}) {
		return ramInputs{}
	}
	return ramInputs{
		more: unique.Make(words),
	}
}

// samePageNext returns the next address in the same 256-byte page. The CPU
// reads the high byte of an indirect pointer from this address.
func samePageNext(address uint16) uint16 {
	return address&0xff00 | uint16(byte(address+1))
}

// samePagePrevious returns the previous address in the same 256-byte page.
func samePagePrevious(address uint16) uint16 {
	return address&0xff00 | uint16(byte(address-1))
}

// ramAddress converts a CPU address to a RAM offset. The mapper checks
// whether cartridge RAM is present and accessible before an access.
func ramAddress(address uint16) (uint16, bool) {
	if address < 0x2000 {
		return address & 0x7ff, true
	}
	if address >= 0x6000 && address < 0x8000 {
		return address - 0x5800, true
	}
	return 0, false
}

func memoryRAM(mem *mapper.Mapper, state mapper.Snapshot, address uint16) (uint16, mapper.RAMAccess) {
	if mem != nil {
		return mem.RAM(state, address)
	}
	if offset, ok := ramAddress(address); ok {
		return offset, mapper.RAMRead | mapper.RAMWrite
	}
	return 0, 0
}
