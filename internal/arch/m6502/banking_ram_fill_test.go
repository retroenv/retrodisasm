package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestFullRAMFillSelectsKnownBank(t *testing.T) {
	for _, base := range []uint16{0, 0x1800, 0x6000} {
		for _, indexY := range []bool{false, true} {
			for _, down := range []bool{false, true} {
				t.Run(fmt.Sprintf("%04X/Y=%t/down=%t", base, indexY, down), func(t *testing.T) {
					pages := 8
					if base == 0x6000 {
						pages = 32
					}

					cart := ramFillCartridge(base, pages, indexY, down)
					mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
					assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
					assert.False(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
				})
			}
		}
	}
}

func TestRAMFillWithUnknownIndexKeepsUnknownBytes(t *testing.T) {
	cart := ramFillCartridge(0x6000, 1, false, false)
	// An unknown initial X can leave the first byte unchanged.
	cart.PRG[0xe002] = 0xa6
	cart.PRG[0xe00b] = 0
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
}

func TestRAMCopyLoopRecordsInterruptTarget(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa2, 0, 0xbd, 0, 0xe2, 0x9d, 0, 3, 0xe8, 0xe0, 3, 0xd0, 0xf5,
		0x4c, 0x0d, 0xe0,
	})
	copy(cart.PRG[0xe200:], []byte{0x4c, 0, 0xe3})
	copy(cart.PRG[0xe300:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0x4000:], []byte{0x4c, 0, 0x80})
	copy(cart.PRG[0xfffa:], []byte{0, 3, 0, 0xe0, 0, 0xe1})
	cart.PRG[0xe100] = 0x40
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(mapper.Mapping) bool {
		return true
	}, 0xe300))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}

func TestRAMCopyLoopRejectsMapperRegisterInRAM(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 34,
		RAM:    1,
		PRG:    make([]byte, 0x10000),
		CHR:    make([]byte, 0x4000),
	}
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state := mem.PowerOn()
	_, access := mem.RAM(state, 0x7ffd)
	assert.Equal(t, mapper.RAMRead|mapper.RAMWrite, access)
	assert.True(t, mem.IsRegister(0x7ffd))
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x8d],
		operand: 0x7ffd,
		size:    3,
	}
	loc := flowLocation{
		context: rootContext,
		state:   state,
	}
	assert.False(t, ex.copyLoopStep(loc, ins, registers{
		a: fullyKnown(2),
	}))
}

func ramFillCartridge(base uint16, pages int, indexY, down bool) *cartridge.Cartridge {
	load := byte(0xa2)
	store := byte(0x9d)
	step := byte(0xe8)
	if indexY {
		load = 0xa0
		store = 0x99
		step = 0xc8
	}

	if down {
		step = 0xca
		if indexY {
			step = 0x88
		}
	}

	loop := make([]byte, 0, pages*3+3)
	for page := range pages {
		address := base + uint16(page*0x100)
		loop = append(loop, store, byte(address), byte(address>>8))
	}

	loop = append(loop, step)
	loop = append(loop, 0xd0, byte(-len(loop)-2))
	code := append([]byte{0xa9, 2, load, 0}, loop...)
	last := base + uint16(pages*0x100-1)
	code = append(code, 0xad, byte(last), byte(last>>8), 0x8d, 0, 0xa0, 0x4c, 0, 0x80)
	cart := &cartridge.Cartridge{
		Mapper: 9,
		RAM:    1,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0x4000:], []byte{0x4c, 0, 0x80})
	copy(cart.PRG[0x6000:], []byte{0x4c, 0, 0x80})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	return cart
}
