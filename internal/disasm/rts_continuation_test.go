package disasm

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestRTSTableKeepsStackedContinuation(t *testing.T) {
	for _, id := range []uint16{9, 30} {
		for _, load := range []byte{0xbd, 0xb9} {
			t.Run(fmt.Sprintf("mapper%d/load%02x", id, load), func(t *testing.T) {
				assertRTSContinuation(t, id, load, []byte{0xa9, 0xe1, 0x48, 0xa9, 0x7f, 0x48}, true)
			})
		}
	}
}

func TestRTSTableRejectsUnprovenContinuation(t *testing.T) {
	for _, test := range []struct {
		name   string
		prefix []byte
	}{
		{
			name:   "unknown high byte",
			prefix: []byte{0xa5, 0xe1, 0x48, 0xa9, 0x7f, 0x48},
		},
		{
			name:   "unknown low byte",
			prefix: []byte{0xa9, 0xe1, 0x48, 0xa5, 0x7f, 0x48},
		},
		{
			name:   "high byte is status",
			prefix: []byte{0xa9, 0xe1, 0x08, 0xa9, 0x7f, 0x48},
		},
		{
			name:   "low byte is status",
			prefix: []byte{0xa9, 0xe1, 0x48, 0xa9, 0x7f, 0x08},
		},
		{
			name:   "target in RAM",
			prefix: []byte{0xa9, 0x6f, 0x48, 0xa9, 0xff, 0x48},
		},
		{
			name:   "target in vectors",
			prefix: []byte{0xa9, 0xff, 0x48, 0xa9, 0xf9, 0x48},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertRTSContinuation(t, 9, 0xb9, test.prefix, false)
		})
	}
}

func TestRTSTableReadsPreviouslyDecodedBytes(t *testing.T) {
	for _, load := range []byte{0xbd, 0xb9} {
		for _, interleaved := range []bool{false, true} {
			for _, protected := range []string{"none", "code hint", "pointer record"} {
				t.Run(fmt.Sprintf("load%02x/interleaved%v/%s", load, interleaved, protected), func(t *testing.T) {
					cart := newBankedCartridge(mmc2Mapper)
					cart.PRG[0xe000] = 0x60
					copy(cart.PRG[0xe100:], []byte{
						0xa6, 0, 0xa4, 1, load, 2, 0xe2, 0x48, load, 0, 0xe2, 0x48, 0x60,
					})
					copy(cart.PRG[0xe200:], []byte{0xa9, 0x60, 0xe3, 0xe3, 0xff, 0xff})
					if interleaved {
						cart.PRG[0xe105] = 1
						copy(cart.PRG[0xe200:], []byte{0x60, 0xe3, 0xa9, 0xe3})
					}
					copy(cart.PRG[0xe3aa:], []byte{0xa9, 0x42, 0x60})
					copy(cart.PRG[0xe361:], []byte{0xa9, 0x43, 0x60})
					copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
					dis := newNESTestProgram(t, cart)
					dis.AddAddressToParse(0xe200, 0xe200, 0, nil, false)
					assert.NoError(t, dis.followExecutionFlow(t.Context()))
					before := dis.mapper.OffsetInfo(0xe200).Code
					assert.True(t, before != "")
					switch protected {
					case "code hint":
						dis.mapper.OffsetInfo(0xe200).CodeHint = program.CodeOffset
					case "pointer record":
						dis.mapper.OffsetInfo(0xe200).SetType(program.FunctionReference)
					}
					dis.AddAddressToParse(0xe100, 0xe100, 0, nil, false)
					assert.NoError(t, dis.followExecutionFlow(t.Context()))
					assert.Equal(t, protected == "none", dis.mapper.OffsetInfo(0xe3aa).Code != "")
					assert.Equal(t, protected == "none", dis.mapper.OffsetInfo(0xe361).Code != "")
					assert.Equal(t, before, dis.mapper.OffsetInfo(0xe200).Code)
				})
			}
		}
	}
}

func assertRTSContinuation(t *testing.T, id uint16, load byte, prefix []byte, want bool) {
	t.Helper()
	cart := newBankedCartridge(id)
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0xa9, 0x80, 0x40})
	code := append([]byte{0xa6, 0, 0xa4, 1}, prefix...)
	code = append(code, load, 4, 0xe2, 0x48, load, 0, 0xe2, 0x48, 0x60)
	copy(cart.PRG[0xe100:], code)
	copy(cart.PRG[0xe180:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xe200:], []byte{0xff, 0x0f, 0x1f, 0x2f, 0xe2, 0xe3, 0xe3, 0xe3})
	for i := range 4 {
		copy(cart.PRG[0xe300+i*16:], []byte{0xa9, byte(i), 0x60})
	}
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := newNESTestProgram(t, cart)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	bank := app.PRG[len(app.PRG)-1]
	base := 0xe000 - bank.ROMOffset
	assert.Equal(t, "lda #$80", bank.Offsets[base+3].Code)
	assert.False(t, bank.Offsets[base+3].IsType(program.FunctionReference|program.JumpTable))
	for i := range 4 {
		assert.Equal(t, fmt.Sprintf("lda #$%02X", i), bank.Offsets[base+0x300+i*16].Code)
	}
	continuation := bank.Offsets[base+0x180].Code
	assert.Equal(t, want, continuation != "")
	if want {
		assert.Equal(t, "lda #$42", continuation)
	}
}
