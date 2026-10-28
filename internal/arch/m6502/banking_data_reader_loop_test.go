package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

// Table records select RAM destinations. Their writes must keep an unrelated pointer.
func TestRAMRecordLoopKeepsCallerPointer(t *testing.T) {
	for _, counter := range []uint16{0x30, 0x230, 0x6010} {
		for _, load := range []byte{0xad, 0xae, 0xac} {
			for _, count := range []byte{2, 18, 64} {
				t.Run(fmt.Sprintf("%04X/%02X/%d", counter, load, count), func(t *testing.T) {
					checkRAMRecordLoop(t, ramRecordLoopCart(counter, load, count))
				})
			}
		}
	}
}

func ramRecordLoopCart(counter uint16, load, count byte) *cartridge.Cartridge {
	code := []byte{0xa9, 0, 0x85, 0x10, 0xa9, 0xe4, 0x85, 0x11, 0xa9, 0}
	code = appendRecordRAM(code, 0x8d, counter)
	loop := len(code)
	code = append(code, 0x20, 0, 0xe3,
		0xa5, 0x10, 0x18, 0x69, 2, 0x85, 0x10, 0x90, 2, 0xe6, 0x11,
	)
	code = appendRecordRAM(code, load, counter)
	compare := byte(0xc9)
	switch load {
	case 0xae:
		compare = 0xe0
	case 0xac:
		compare = 0xc0
	}

	code = append(code, compare, count)
	code = append(code, 0xd0, byte(loop-len(code)-2), 0x60)
	cart := counterLoopCartridge(code)
	cart.RAM = 1
	reader := appendRecordRAM(nil, 0xad, counter)
	reader = append(reader, 0xc9, count, 0x90, 1, 0x60,
		0xa0, 0, 0xb1, 0x10, 0x85, 0x40, 0xc8, 0xb1, 0x10, 0x85, 0x41,
		0xa0, 0, 0xa9, 0, 0x91, 0x40,
	)
	reader = appendRecordRAM(reader, 0xee, counter)
	copy(cart.PRG[0xe300:], append(reader, 0x60))
	for index := range int(count) {
		copy(cart.PRG[0xe400+2*index:], []byte{byte(index), 4})
	}

	copy(cart.PRG[0xe500:], []byte{0x6c, 0x20, 0})
	return cart
}

func appendRecordRAM(code []byte, opcode byte, address uint16) []byte {
	if address < 0x100 {
		return append(code, opcode-8, byte(address))
	}
	return append(code, opcode, byte(address), byte(address>>8))
}

func checkRAMRecordLoop(t *testing.T, cart *cartridge.Cartridge) {
	t.Helper()

	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	regs := registers{}
	regs.ram.write(0x20, fullyKnown(0))
	regs.ram.write(0x21, fullyKnown(0xe2))
	ex.callFrom(0xe100, returnSite{
		context:   rootContext,
		pc:        0xe500,
		state:     mem.PowerOn(),
		registers: regs,
	})
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, ex.limited)
	returned := false
	for loc, regs := range ex.seen {
		if loc.context == rootContext && loc.pc == 0xe500 {
			returned = true
			assert.Equal(t, fullyKnown(0), regs.ram.read(0x20))
			assert.Equal(t, fullyKnown(0xe2), regs.ram.read(0x21))
		}
	}

	assert.True(t, returned)
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
}
