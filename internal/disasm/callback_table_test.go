package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestInterruptCallbackStoredFromROMTable(t *testing.T) {
	for _, test := range []struct {
		prefix []byte
		load   byte
		store  byte
	}{
		{prefix: []byte{0xad, 0x16, 0x40, 0x0a, 0xaa}, load: 0xbd, store: 0x85},
		{prefix: []byte{0xad, 0x16, 0x40, 0x0a, 0xa8}, load: 0xb9, store: 0x85},
		{prefix: []byte{0xad, 0x16, 0x40, 0x0a, 0xaa}, load: 0xbc, store: 0x84},
		{prefix: []byte{0xad, 0x16, 0x40, 0x0a, 0xa8}, load: 0xbe, store: 0x86},
	} {
		cart := callbackTableCartridge(test.prefix, test.load, test.store, false)
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, "rti", app.PRG[7].Offsets[0x100].Code)
		assert.Equal(t, "rti", app.PRG[7].Offsets[0x110].Code)
	}
}

func TestCallbackROMTableRequiresAlignedIndex(t *testing.T) {
	for _, prefix := range [][]byte{{0xae, 0x16, 0x40}, {0xad, 0x16, 0x40, 0xd0, 1, 0x0a, 0xaa}} {
		cart := callbackTableCartridge(prefix, 0xbd, 0x85, false)
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, "", app.PRG[7].Offsets[0x100].Code)
		assert.Equal(t, "", app.PRG[7].Offsets[0x110].Code)
	}
}

func TestCallbackROMTableKnownIndexSkipsInvalidPrefix(t *testing.T) {
	cart := callbackTableCartridge([]byte{0xa2, 2}, 0xbd, 0x85, true)
	copy(cart.PRG[0xe300:], []byte{0, 0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "", app.PRG[7].Offsets[0x100].Code)
	assert.Equal(t, "rti", app.PRG[7].Offsets[0x110].Code)
}

func TestCallbackROMTableSupportsOddAlignment(t *testing.T) {
	cart := callbackTableCartridge([]byte{0xad, 0x16, 0x40, 0x09, 1, 0x29, 3, 0xaa}, 0xbd, 0x85, false)
	copy(cart.PRG[0xe300:], []byte{0, 0, 0xe1, 0x10, 0xe1})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "rti", app.PRG[7].Offsets[0x100].Code)
	assert.Equal(t, "rti", app.PRG[7].Offsets[0x110].Code)
}

func TestCallbackROMTableRequiresCodeUse(t *testing.T) {
	for _, data := range []bool{false, true} {
		prefix := []byte{0xad, 0x16, 0x40, 0x0a, 0xaa}
		if data {
			prefix = append([]byte{0xb1, 0x19}, prefix...)
		}
		cart := callbackTableCartridge(prefix, 0xbd, 0x85, false)
		if !data {
			cart.PRG[0xe080] = 0x40
		}
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, "", app.PRG[7].Offsets[0x100].Code)
		assert.Equal(t, "", app.PRG[7].Offsets[0x110].Code)
	}
}

func TestCallbackROMTablePointerRAM(t *testing.T) {
	for _, test := range []struct {
		first   uint16
		second  uint16
		pointer uint16
		keep    bool
	}{
		{first: 0x819, second: 0x101a, pointer: 0x1819, keep: true},
		{first: 0x2ff, second: 0x200, pointer: 0xaff, keep: true},
		{first: 0x6100, second: 0x6101, pointer: 0x6100, keep: true},
		{first: 0x119, second: 0x11a, pointer: 0x119},
		{first: 0x919, second: 0x111a, pointer: 0x1919},
		{first: 0x2000, second: 0x2001, pointer: 0x2000},
	} {
		cart := callbackTableCartridge(nil, 0xbd, 0x85, false)
		cart.RAM = 1
		code := make([]byte, 0, 20)
		code = append(code, 0xad, 0x16, 0x40, 0x0a, 0xaa,
			0xbd, 0, 0xe3, 0x8d, byte(test.first), byte(test.first>>8),
			0xbd, 1, 0xe3, 0x8d, byte(test.second), byte(test.second>>8))
		end := byte(len(code))
		code = append(code, 0x4c, end, 0xe0)
		copy(cart.PRG[0xe000:], code)
		copy(cart.PRG[0xe080:], []byte{0x6c, byte(test.pointer), byte(test.pointer >> 8)})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		app, err := dis.analyzeMappings(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, test.keep, app.PRG[7].Offsets[0x100].Code == "rti")
		assert.Equal(t, test.keep, app.PRG[7].Offsets[0x110].Code == "rti")
	}
}

func callbackTableCartridge(prefix []byte, load, store byte, highFirst bool) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	first := byte(0)
	second := byte(1)
	low := byte(0x19)
	high := byte(0x1a)
	if highFirst {
		first, second = second, first
		low, high = high, low
	}
	code := append([]byte{}, prefix...)
	code = append(code, load, first, 0xe3, store, low, load, second, 0xe3, store, high)
	end := byte(len(code))
	code = append(code, 0x4c, end, 0xe0)
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0xe080:], []byte{0x6c, 0x19, 0})
	copy(cart.PRG[0xe300:], []byte{0, 0xe1, 0x10, 0xe1})
	cart.PRG[0xe100] = 0x40
	cart.PRG[0xe110] = 0x40
	copy(cart.PRG[0xfffa:], []byte{0x80, 0xe0, 0, 0xe0, 0, 0})
	return cart
}
