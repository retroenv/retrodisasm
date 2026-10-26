package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

const zeroPageStoreTestValue = 0x5a

func TestZeroPageStoresMatchConcreteIndexes(t *testing.T) {
	var ram ramConstants
	for address := range 256 {
		ram.write(uint16(address), fullyKnown(byte(address)))
	}
	for _, opcode := range []byte{0x95, 0x96} {
		for shift := range 5 {
			for _, index := range partialADCInputs(shift, 0xa5) {
				for _, base := range []uint16{0, 0x55, 0xf0, 0xff} {
					ins := flowInstruction{
						op:      cpu6502.Opcodes[opcode],
						operand: base,
					}
					regs := registers{
						a:   fullyKnown(zeroPageStoreTestValue),
						x:   index,
						ram: ram,
					}
					if opcode == 0x96 {
						regs.x = fullyKnown(zeroPageStoreTestValue)
						regs.y = index
					}
					got := ins.applyRAM(nil, mapper.Snapshot{}, regs)
					want := enumerateZeroPageStore(base, index)
					for address := range 256 {
						assert.Equal(t, want[address], got.read(uint16(address)))
					}
				}
			}
		}
	}
}

func enumerateZeroPageStore(base uint16, index knownByte) [256]knownByte {
	var result [256]knownByte
	first := true
	for concrete := range 256 {
		if byte(concrete)&index.mask != index.value {
			continue
		}
		target := (int(base) + concrete) % 256
		for address := range 256 {
			value := byte(address)
			if address == target {
				value = zeroPageStoreTestValue
			}
			if first {
				result[address] = fullyKnown(value)
			} else {
				result[address].mask &^= result[address].value ^ value
				result[address].value &= result[address].mask
			}
		}

		first = false
	}

	return result
}
