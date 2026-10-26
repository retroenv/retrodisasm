package pipeline

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

type interleavedTableTest struct {
	load      byte
	highFirst bool
	bigEndian bool
	aligned   bool
}

func TestInterleavedJumpTableLoadVariants(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9, 0xbe, 0xbc} {
		for _, highFirst := range []bool{false, true} {
			for _, bigEndian := range []bool{false, true} {
				t.Run(fmt.Sprintf("%02X/%t/%t", load, highFirst, bigEndian), func(t *testing.T) {
					cart := interleavedTableCart(interleavedTableTest{
						load:      load,
						highFirst: highFirst,
						bigEndian: bigEndian,
						aligned:   true,
					})
					app, _, _ := disassembleBanked(t, cart, "ca65", false)
					assert.True(t, app.PRG[0].Offsets[0x200].IsType(program.CodeOffset))
					assert.True(t, app.PRG[0].Offsets[0x210].IsType(program.CodeOffset))
					assert.False(t, app.PRG[0].Offsets[0x220].IsType(program.CodeOffset))
				})
			}
		}
	}
}

func TestInterleavedJumpTableRequiresAlignedIndex(t *testing.T) {
	cart := interleavedTableCart(interleavedTableTest{
		load:      0xbd,
		bigEndian: true,
	})
	app, _, _ := disassembleBanked(t, cart, "ca65", false)
	assert.False(t, app.PRG[0].Offsets[0x200].IsType(program.CodeOffset))
	assert.False(t, app.PRG[0].Offsets[0x210].IsType(program.CodeOffset))
}

func TestInterleavedJumpTableOutput(t *testing.T) {
	for _, format := range []string{"ca65", "asm6", "nesasm", "retroasm"} {
		for _, split := range []bool{false, true} {
			t.Run(format+"/"+strconv.FormatBool(split), func(t *testing.T) {
				cart := interleavedTableCart(interleavedTableTest{
					load:      0xbd,
					highFirst: true,
					bigEndian: true,
					aligned:   true,
				})
				app, opts, _ := disassembleBanked(t, cart, format, split)
				assert.True(t, app.PRG[0].Offsets[0x200].IsType(program.CodeOffset))
				assert.True(t, app.PRG[0].Offsets[0x210].IsType(program.CodeOffset))
				t.Run("reassembly", func(t *testing.T) {
					verifyBankedOutput(t, format, opts, cart, app)
				})
			})
		}
	}
}

func TestInterleavedJumpTableStopsAtReachedCode(t *testing.T) {
	cart := interleavedTableCart(interleavedTableTest{
		load:      0xbd,
		bigEndian: true,
		aligned:   true,
	})
	copy(cart.PRG[0x100:], []byte{0x82, 0, 0x82, 0x10, 0x82, 0x20, 0x82, 0x30})
	copy(cart.PRG[0x108:], []byte{
		0xa9, 0x80, 0xad, 0x16, 0x40, 0x0a, 0xaa,
		0xbd, 1, 0x81, 0x85, 0x40, 0xbd, 0, 0x81, 0x85, 0x41, 0x6c, 0x40, 0,
	})
	copy(cart.PRG[0xa9:], []byte{0xa9, 0x7f, 0x60})
	copy(cart.PRG[0x230:], []byte{0xa9, 3, 0x60})
	app, _, _ := disassembleBanked(t, cart, "ca65", false)
	for _, target := range []int{0x200, 0x210, 0x220, 0x230} {
		assert.True(t, app.PRG[0].Offsets[target].IsType(program.CodeOffset))
	}
	assert.False(t, app.PRG[0].Offsets[0xa9].IsType(program.CodeOffset))
}

func interleavedTableCart(test interleavedTableTest) *cartridge.Cartridge {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x8000)
	table := []byte{0, 0x82, 0x10, 0x82, 0, 0, 0x20, 0x82}
	low := byte(0)
	high := byte(1)
	if test.bigEndian {
		low, high = high, low
		for i := 0; i < len(table); i += 2 {
			table[i], table[i+1] = table[i+1], table[i]
		}
	}
	copy(cart.PRG[0x100:], table)
	// The same RAM pointer also supplies a data read before the dispatch.
	code := []byte{0xa0, 0, 0xb1, 0x40, 0xad, 0x16, 0x40}
	if test.aligned {
		code = append(code, 0x0a)
	}
	transfer := byte(0xaa)
	store := byte(0x85)
	switch test.load {
	case 0xb9:
		transfer = 0xa8

	case 0xbe:
		transfer = 0xa8
		store = 0x86

	case 0xbc:
		store = 0x84
	}

	first := []byte{test.load, low, 0x81, store, 0x40}
	second := []byte{test.load, high, 0x81, store, 0x41}
	if test.highFirst {
		first, second = second, first
	}
	code = append(code, transfer)
	code = append(code, first...)
	code = append(code, second...)
	code = append(code, 0x6c, 0x40, 0)
	copy(cart.PRG[0x108:], code)
	for _, target := range []int{0x200, 0x210, 0x220} {
		copy(cart.PRG[target:], []byte{0xa9, 1, 0x60})
	}
	copy(cart.PRG[0x7ffc:], []byte{8, 0x81})
	return cart
}
