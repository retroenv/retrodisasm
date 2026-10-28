package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

const (
	streamHandlerCount  = 5
	streamDecoderPC     = 0xe200
	streamReturnPC      = 0xe900
	streamHandlerPC     = 0xe600
	streamHandlerStride = 16
	streamResultRAM     = 0x60
)

// The final zero record must return with the results of all preceding handlers.
func TestStreamLoopKeepsHandlerResults(t *testing.T) {
	for _, source := range []uint16{0xe400, 0xe4ff} {
		for _, pointer := range []byte{0x20, 0xfe} {
			for _, mode := range []byte{0xb1, 0xa1} {
				t.Run(fmt.Sprintf("%04X/%02X/%02X", source, pointer, mode), func(t *testing.T) {
					checkStreamLoop(t, source, pointer, mode)
				})
			}
		}
	}
}

func checkStreamLoop(t *testing.T, source uint16, pointer, mode byte) {
	t.Helper()

	mem, err := mapper.New(&Arch6502{}, streamLoopCart(source, pointer, mode))
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	regs := registers{}
	regs.ram.write(uint16(pointer), fullyKnown(byte(source)))
	regs.ram.write(uint16(pointer+1), fullyKnown(byte(source>>8)))
	ex.callFrom(streamDecoderPC, returnSite{
		context:   rootContext,
		pc:        streamReturnPC,
		state:     mem.PowerOn(),
		registers: regs,
	})
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, ex.limited)
	found := false
	for loc, returned := range ex.seen {
		if loc.context != rootContext || loc.pc != streamReturnPC {
			continue
		}
		found = true
		for index := range streamHandlerCount {
			assert.Equal(t, fullyKnown(byte(index+1)), returned.ram.read(uint16(streamResultRAM+index)))
		}
	}

	assert.True(t, found)
}

func streamLoopCart(source uint16, pointer, mode byte) *cartridge.Cartridge {
	cart := counterLoopCartridge([]byte{0x60})
	load := byte(0xa0)
	if mode == 0xa1 {
		load = 0xa2
	}
	copy(cart.PRG[streamDecoderPC:], []byte{
		load, 0, mode, pointer, 0x85, 0x40,
		0xe6, pointer, 0xd0, 2, 0xe6, pointer + 1,
		mode, pointer, 0xf0, 11, 0x85, 0x41,
		0xe6, pointer, 0xd0, 2, 0xe6, pointer + 1,
		0x6c, 0x40, 0, 0x60,
	})
	for index := range streamHandlerCount {
		handler := uint16(streamHandlerPC + streamHandlerStride*index)
		copy(cart.PRG[int(source)+2*index:], []byte{byte(handler), byte(handler >> 8)})
		copy(cart.PRG[handler:], []byte{
			0xa9, byte(index + 1), 0x85, byte(streamResultRAM + index),
			0x4c, byte(streamDecoderPC & 0xff), byte(streamDecoderPC >> 8),
		})
	}

	copy(cart.PRG[int(source)+2*streamHandlerCount:], []byte{0, 0})
	cart.PRG[streamReturnPC] = 0x60
	return cart
}
