package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestJumpTableBeforeFunctionEntry(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9} {
		for _, test := range []struct {
			name    string
			low     byte
			high    byte
			pointer byte
			keep    bool
		}{
			{
				name:    "little endian",
				low:     0x80,
				high:    0x81,
				pointer: 0x20,
				keep:    true,
			},
			{
				name:    "other pointer",
				low:     0x80,
				high:    0x81,
				pointer: 0x30,
			},
			{
				name:    "reversed bytes",
				low:     0x81,
				high:    0x80,
				pointer: 0x20,
			},
			{
				name:    "same byte",
				low:     0x80,
				high:    0x80,
				pointer: 0x20,
			},
		} {
			t.Run(fmt.Sprintf("load=%02x/%s", load, test.name), func(t *testing.T) {
				cart := newBankedCartridge(mmc2Mapper)
				copy(cart.PRG[0xe100:], []byte{0x4c, 0, 0xe0})
				copy(cart.PRG[0xe000:], []byte{
					0xa5, 0x10, 0x0a, 0xaa, 0xa8,
					load, test.low, 0xe0, 0x85, 0x20,
					load, test.high, 0xe0, 0x85, 0x21, 0x6c, test.pointer, 0,
				})
				copy(cart.PRG[0xe080:], []byte{0, 0xe2, 0x10, 0xe2})
				copy(cart.PRG[0xe200:], []byte{0xa9, 1, 0x60})
				copy(cart.PRG[0xe210:], []byte{0xa9, 2, 0x60})
				copy(cart.PRG[0xfffc:], []byte{0, 0xe1})
				dis := newNESTestProgram(t, cart)
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				assert.Equal(t, test.keep, physicalProgramOffset(app, 0xe200).Code == "lda #$01")
				assert.Equal(t, test.keep, physicalProgramOffset(app, 0xe210).Code == "lda #$02")
			})
		}
	}
}

func TestIndirectCallKeepsContinuation(t *testing.T) {
	for _, banked := range []bool{false, true} {
		for _, test := range []struct {
			name string
			code []byte
		}{
			{
				name: "trampoline",
				code: []byte{0x6c, 0x3b, 0x60},
			},
			{
				name: "saved registers",
				code: []byte{0x48, 0x48, 0x08, 0x28, 0x68, 0x68, 0x6c, 0x3b, 0x60},
			},
			{
				name: "conditional stack reads",
				code: []byte{0xd0, 2, 0x68, 0x68, 0x6c, 0x3b, 0x60},
			},
			{
				name: "external table",
				code: []byte{0xa2, 0, 0xbd, 0x20, 0xe1, 0x85, 0, 0xbd, 0x21, 0xe1, 0x85, 1, 0x6c, 0, 0},
			},
		} {
			t.Run(fmt.Sprintf("%s/banked=%t", test.name, banked), func(t *testing.T) {
				cart := cartridge.New()
				if banked {
					cart.Mapper = 9
					cart.PRG = make([]byte, 0x10000)
				}
				base := len(cart.PRG) - 0x2000
				// The continuation starts with bytes that also form a ROM pointer.
				copy(cart.PRG[base:], []byte{0x20, 0, 0xe1, 0xa9, 0x80, 0x60})
				copy(cart.PRG[base+0x100:], test.code)
				copy(cart.PRG[base+0x120:], []byte{0x30, 0xe1, 0, 0})
				cart.PRG[base+0x130] = 0x60
				copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xe0})
				dis := newNESTestProgram(t, cart)
				// testProgram uses $8000 as the NROM reset address.
				if !banked {
					copy(cart.PRG, []byte{0x4c, 0, 0xe0})
				}
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				found := false
				for _, bank := range app.PRG {
					if base < bank.ROMOffset || base >= bank.ROMOffset+len(bank.Offsets) {
						continue
					}
					index := base - bank.ROMOffset
					found = true
					assert.Equal(t, "lda #$80", bank.Offsets[index+3].Code)
					assert.False(t, bank.Offsets[index+3].IsType(program.FunctionReference|program.JumpTable))
					if test.name == "external table" {
						assert.Equal(t, "rts", bank.Offsets[index+0x130].Code)
					}
				}
				assert.True(t, found)
			})
		}
	}
}

func TestStackedIndirectCallKeepsContinuation(t *testing.T) {
	for _, banked := range []bool{false, true} {
		for _, test := range []struct {
			name string
			code []byte
			keep bool
		}{
			{
				name: "return after jump",
				code: []byte{0xa9, 0xe0, 0x48, 0xa9, 8, 0x48},
				keep: true,
			},
			{
				name: "other address",
				code: []byte{0xa9, 0xe0, 0x48, 0xa9, 9, 0x48},
			},
			{
				name: "status push",
				code: []byte{0xa9, 0xe0, 0x08, 0xa9, 8, 0x48},
			},
			{
				name: "register load",
				code: []byte{0xa2, 0xe0, 0x48, 0xa9, 8, 0x48},
			},
			{
				name: "low byte first",
				code: []byte{0xa9, 8, 0x48, 0xa9, 0xe0, 0x48},
			},
		} {
			t.Run(fmt.Sprintf("%s/banked=%t", test.name, banked), func(t *testing.T) {
				cart := cartridge.New()
				if banked {
					cart.Mapper = 9
					cart.PRG = make([]byte, 0x10000)
				}
				base := len(cart.PRG) - 0x2000
				copy(cart.PRG[base:], test.code)
				copy(cart.PRG[base+6:], []byte{0x6c, 0x19, 0, 0xa9, 0x42, 0x40})
				copy(cart.PRG[len(cart.PRG)-4:], []byte{0, 0xe0})
				dis := newNESTestProgram(t, cart)
				if !banked {
					copy(cart.PRG, []byte{0x4c, 0, 0xe0})
				}
				app, err := dis.analyzeMappings(t.Context())
				assert.NoError(t, err)
				found := false
				for _, bank := range app.PRG {
					if base < bank.ROMOffset || base+12 > bank.ROMOffset+len(bank.Offsets) {
						continue
					}
					found = true
					info := bank.Offsets[base-bank.ROMOffset+9]
					assert.Equal(t, test.keep, info.Code == "lda #$42")
				}
				assert.True(t, found)
			})
		}
	}
}

func TestInlineCallResumesAfterOperands(t *testing.T) {
	for _, size := range []byte{2, 3} {
		t.Run(fmt.Sprintf("size=%d", size), func(t *testing.T) {
			cart := newBankedCartridge(mmc2Mapper)
			var code []byte
			for range 2 {
				code = append(code, 0x20, 0, 0xe1, 0, 0xe2)
				if size == 3 {
					code = append(code, 3)
				}
				code = append(code, 0xa9, 0x42)
			}
			code = append(code, 0x40)
			copy(cart.PRG[0xe000:], code)
			copy(cart.PRG[0xe100:], []byte{
				0x68, 0x85, 0x16, 0x68, 0x85, 0x17,
				0xa5, 0x16, 0x18, 0x69, size, 0xa8,
				0xa5, 0x17, 0x69, 0, 0x48, 0x98, 0x48,
				0xa0, 1, 0xb1, 0x16, 0x85, 0x18, 0xc8, 0xb1, 0x16, 0x85, 0x19, 0x6c, 0x18, 0,
			})
			cart.PRG[0xe200] = 0x60
			copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
			dis := newNESTestProgram(t, cart)
			app, err := dis.analyzeMappings(t.Context())
			assert.NoError(t, err)
			bank := app.PRG[7]
			for i := range 2 {
				start := i * (5 + int(size))
				assert.True(t, bank.Offsets[start+3].IsType(program.FunctionReference))
				assert.Equal(t, "lda #$42", bank.Offsets[start+3+int(size)].Code)
			}
			assert.Equal(t, "rts", bank.Offsets[0x200].Code)
			assert.Equal(t, "rti", bank.Offsets[len(code)-1].Code)
		})
	}
}

// TestJumpTableScanStopsAfterLastPRGAddress has a word table that ends
// immediately before three valid interrupt vectors. The scan reads the
// vectors as table entries and then must stop at the end of the PRG.
func TestJumpTableScanStopsAfterLastPRGAddress(t *testing.T) {
	cart := newNROMCartridge()
	copy(cart.PRG, []byte{
		0x0a, 0xa8, // asl a, tay
		0xb9, 0xf6, 0xff, 0x85, 0x2e, // lda $FFF6,y, sta $2E
		0xb9, 0xf7, 0xff, 0x85, 0x2f, // lda $FFF7,y, sta $2F
		0x6c, 0x2e, 0x00, // jmp ($2E)
	})
	copy(cart.PRG[0x100:], []byte{0xa9, 1, 0x60})
	copy(cart.PRG[0x110:], []byte{0xa9, 2, 0x60})
	cart.PRG[0x120] = 0x40
	cart.PRG[0x130] = 0x40
	copy(cart.PRG[0x7ff6:], []byte{0x00, 0x81, 0x10, 0x81})
	copy(cart.PRG[0x7ffa:], []byte{0x20, 0x81, 0x00, 0x80, 0x30, 0x81})

	dis := newNESTestProgram(t, cart)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[0]
	assert.True(t, bank.Offsets[0x7ff6].IsType(program.FunctionReference))
	assert.True(t, bank.Offsets[0x7ff8].IsType(program.FunctionReference))
	assert.Equal(t, "lda #$01", bank.Offsets[0x100].Code)
	assert.Equal(t, "lda #$02", bank.Offsets[0x110].Code)
}
