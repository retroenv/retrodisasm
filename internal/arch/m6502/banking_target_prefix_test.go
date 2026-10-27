package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestGuessedTransferChecksTargetPrefix(t *testing.T) {
	for _, transfer := range [][]byte{{0x20, 0, 0xc2, 0x60}, {0x4c, 0, 0xc2}, {0x10, 0x7e, 0x60}} {
		for _, test := range []struct {
			speculative bool
			hinted      bool
		}{
			{speculative: true},
			{speculative: true, hinted: true},
			{},
		} {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xc180:], transfer)
			copy(cart.PRG[0xc200:], []byte{0x01, 0x20, 0xbb, 0xd7, 0xa9, 0x03, 0x85, 0x15, 0x60})
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			hints := returnTestHints(false, 0)
			if test.hinted {
				hints.CodeHint = targetCodeHint
			}

			ex := newMappingExplorer(mem, hints, false)
			ex.enqueueResolved(flowLocation{
				context:     rootContext,
				state:       mem.PowerOn(),
				pc:          0xc180,
				speculative: test.speculative,
			}, registers{})
			assert.NoError(t, ex.explore(t.Context()))
			decoded := false
			for entry := range ex.exploredCode() {
				decoded = decoded || entry.pc == 0xc200
			}

			assert.Equal(t, !test.speculative || test.hinted, decoded)
		}
	}
}

func TestTransferPrefixKeepsCallDataAndControlReads(t *testing.T) {
	for _, test := range []struct {
		mapper uint16
		code   []byte
	}{
		{
			mapper: 9,
			code:   []byte{0x20, 0, 0xc3, 0xff, 0xff, 0xff},
		},
		{
			mapper: 111,
			code:   []byte{0xad, 0, 0x50, 0xff, 0xff, 0xff},
		},
	} {
		cart := &cartridge.Cartridge{
			Mapper: test.mapper,
			PRG:    make([]byte, 0x10000),
		}
		copy(cart.PRG, test.code)
		cart.PRG[0xc300] = 0x60
		mem, err := mapper.New(&Arch6502{}, cart)
		assert.NoError(t, err)
		ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
		assert.True(t, ex.allowedTransferTarget(mem.PowerOn(), 0x8000, true))
	}
}
