package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestPartialADCAgreesWithConcreteInputs(t *testing.T) {
	for shift := range 5 {
		for _, left := range partialADCInputs(shift, 0xa5) {
			for _, right := range partialADCInputs(shift, 0x5a) {
				for _, carry := range []knownByte{fullyKnown(0), fullyKnown(1), {}} {
					for _, subtract := range []bool{false, true} {
						result, outputCarry := addKnown(left, right, carry, subtract)
						want, wantCarry := enumeratePartialADC(left, right, carry, subtract)
						assert.Equal(t, want, result)
						assert.Equal(t, wantCarry, outputCarry)
					}
				}
			}
		}
	}
}

func TestPartialADCWithKnownOperands(t *testing.T) {
	for left := range 256 {
		for right := range 256 {
			for carry := range 2 {
				for _, subtract := range []bool{false, true} {
					a := fullyKnown(byte(left))
					b := fullyKnown(byte(right))
					c := fullyKnown(byte(carry))
					got, gotCarry := addPartialKnown(a, b, c, subtract)
					want, wantCarry := addKnown(a, b, c, subtract)
					assert.Equal(t, want, got)
					assert.Equal(t, wantCarry, gotCarry)
				}
			}
		}
	}
}

func TestPartialADCConstrainsMapperWrites(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 8 {
		cart.PRG[bank*0x2000] = 0x40
	}
	copy(cart.PRG[0xe000:], []byte{0xad, 0x16, 0x40, 0x29, 0xf0, 0x18, 0x69, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0x2000), 0x8000))
}

func partialADCInputs(shift int, fixed byte) []knownByte {
	inputs := make([]knownByte, 0, 81)
	for mask := range 16 {
		for value := range 16 {
			if value & ^mask != 0 {
				continue
			}
			outside := ^byte(15 << shift)
			inputs = append(inputs, knownByte{
				value: byte(value<<shift) | fixed&outside,
				mask:  byte(mask<<shift) | outside,
			})
		}
	}

	return inputs
}

func enumeratePartialADC(left, right, carry knownByte, subtract bool) (knownByte, knownByte) {
	var first uint16
	firstValue := true
	mask := uint16(0x1ff)
	for a := range 256 {
		if byte(a)&left.mask != left.value {
			continue
		}
		for b := range 256 {
			if byte(b)&right.mask != right.value {
				continue
			}
			for c := range 2 {
				if byte(c)&carry.mask&1 != carry.value {
					continue
				}
				operand := byte(b)
				if subtract {
					operand = ^operand
				}
				result := uint16(a) + uint16(operand) + uint16(c)
				if firstValue {
					first = result
					firstValue = false
				}
				mask &^= first ^ result
			}
		}
	}
	result := knownByte{
		value: byte(first & mask),
		mask:  byte(mask),
	}
	if mask&0x100 == 0 {
		return result, knownByte{}
	}

	return result, fullyKnown(byte(first >> 8))
}

func TestArithmeticMapperWriteRequestsCallerRAM(t *testing.T) {
	for _, body := range [][]byte{
		{0xa5, 0x10, 0x18, 0x69, 2, 0x8d, 0, 0xa0, 0x60},
		{0xa5, 0x10, 0x38, 0xe9, 0xfe, 0x8d, 0, 0xa0, 0x60},
		{0xa9, 2, 0x18, 0x65, 0x10, 0x8d, 0, 0xa0, 0x60},
		{0x18, 0x65, 0x10, 0x8d, 0, 0xa0, 0x60},
	} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		for bank := range 8 {
			cart.PRG[bank*0x2000] = 0x40
		}
		copy(cart.PRG[0xe000:], []byte{0xa9, 0xf0, 0x85, 0x10, 0xa9, 2, 0x20, 0, 0xe1, 0x4c, 0, 0x80})
		for index := range 33 {
			cart.PRG[0xe100+index] = 0xea
		}
		copy(cart.PRG[0xe121:], body)
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
	}
}

func TestArithmeticReturnKeepsCarryInput(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	for bank := range 8 {
		cart.PRG[bank*0x2000] = 0x40
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0xff, 0x20, 0, 0xe1, 0x90, 8,
		0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
		0xa9, 0, 0x8d, 0, 0xa0, 0x4c, 0, 0x80,
	})
	for index := range 33 {
		cart.PRG[0xe100+index] = 0xea
	}
	copy(cart.PRG[0xe121:], []byte{0x18, 0x69, 1, 0xa9, 0, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
}
