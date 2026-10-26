package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestPartialAddMatchesAllConcreteInputs(t *testing.T) {
	for mask := range 256 {
		for value := range 256 {
			if value & ^mask != 0 {
				continue
			}
			input := knownByte{
				value: byte(value),
				mask:  byte(mask),
			}
			for delta := range 256 {
				got := input.add(byte(delta))
				want := enumeratePartialAdd(input, byte(delta))
				assert.Equal(t, want, got, "mask=%02X value=%02X delta=%02X", mask, value, delta)
			}
		}
	}
}

func enumeratePartialAdd(input knownByte, delta byte) knownByte {
	result := knownByte{
		value: input.value + delta,
		mask:  0xff,
	}
	unknown := ^input.mask
	for subset := unknown; ; subset = (subset - 1) & unknown {
		concrete := (input.value | subset) + delta
		result.mask &^= result.value ^ concrete
		if subset == 0 {
			break
		}
	}
	result.value &= result.mask

	return result
}

func TestPartialCounterKeepsMapperBits(t *testing.T) {
	for _, step := range []byte{0xe8, 0xca, 0xc8, 0x88, 0xee, 0xce} {
		initial := byte(0)
		if step == 0xca || step == 0x88 || step == 0xce {
			initial = 2
		}
		code := []byte{0xad, 0x16, 0x40, 0x29, 0xf0, 0x09, initial}
		switch step {
		case 0xee, 0xce:
			code = append(code, 0x8d, 0x10, 2, step, 0x10, 2, 0xad, 0x10, 2, 0x8d, 0, 0xa0)
		case 0xc8, 0x88:
			code = append(code, 0xa8, step, 0x8c, 0, 0xa0)
		default:
			code = append(code, 0xaa, step, 0x8e, 0, 0xa0)
		}
		code = append(code, 0x4c, 0, 0x80)
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		for bank := range 8 {
			cart.PRG[bank*0x2000] = 0x60
		}
		copy(cart.PRG[0xe000:], code)
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x2000), 0x8000), "step %02X", step)
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000), "step %02X", step)
	}
}
