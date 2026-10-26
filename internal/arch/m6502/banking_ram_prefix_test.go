package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMInterruptRunsPrefixBeforeJump(t *testing.T) {
	for _, entry := range []uint16{0x29, 0x300, 0xb00, 0x6000} {
		code := []byte{0x48, 0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80}
		reset := ramPrefixInitializer(entry, code)
		reset = append(reset, 0xa9, 0x55, 0x85, 0x10, 0xa2, 7, 0x60)
		cart := ramInterruptTestCart(entry, reset)
		for bank := range 4 {
			cart.PRG[bank*0x2000] = 0x40
		}
		mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
		assert.False(t, markedEntry(mem, ex, lowerBank(0), 0x8000))
		found := false
		for loc, regs := range ex.seen {
			if loc.pc != 0x8000 {
				continue
			}
			found = true
			assert.Equal(t, fullyKnown(2), regs.a)
			assert.False(t, regs.x.known())
			assert.False(t, regs.ram.read(0x10).known())
			assert.Equal(t, uint8(1), regs.stack.depth)
			assert.False(t, regs.stack.values[0].known())
		}
		assert.True(t, found)
	}
}

func TestRAMInterruptPrefixWithoutTarget(t *testing.T) {
	code := []byte{0x48, 0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0}
	prefix := code[:6]
	reset := ramPrefixInitializer(0x300, code)
	reset = append(reset, 0x60)
	_, ex := exploreTestCart(t, ramInterruptTestCart(0x300, reset), mapper.ExplorationHints{})
	assert.Equal(t, []mapper.RAMInterruptProgram{{
		Entry:  0x300,
		Prefix: string(prefix),
	}}, ex.ramInterruptEntries())
	assert.Empty(t, ex.ramInterrupts)
}

func TestRAMInterruptHintReplaysPrefix(t *testing.T) {
	for _, prefix := range []string{"", "\x48\xa9\x02\x8d\x00\xa0"} {
		cart := ramInterruptTestCart(0x300, []byte{0x60})
		for bank := range 4 {
			cart.PRG[bank*0x2000] = 0x40
		}
		if prefix != "" {
			cart.PRG[0] = 0x02
		}
		ar := &Arch6502{}
		mem, err := mapper.New(ar, cart)
		assert.NoError(t, err)
		ex, err := ar.explore(t.Context(), mem, mapper.ExplorationHints{
			Entries: []mapper.Entry{{
				State:           mem.PowerOn(),
				Address:         0x8000,
				Speculative:     true,
				Vector:          cpu6502.NMIAddress,
				InterruptPrefix: prefix,
			}},
		})
		assert.NoError(t, err)
		bank := 0
		if prefix != "" {
			bank = 0x4000
		}
		assert.True(t, markedEntry(mem, ex, lowerBank(bank), 0x8000))
		assert.Equal(t, prefix == "", markedEntry(mem, ex, lowerBank(0), 0x8000))
	}
}

func TestRAMInterruptRejectsUnsafePrefixes(t *testing.T) {
	for _, code := range [][]byte{
		{0xd0, 0, 0x4c, 0, 0xe2},
		{0x20, 0, 0xe2, 0x4c, 0, 0xe2},
		{0xa9, 0x60, 0x8d, 0, 3, 0x4c, 0, 0xe2},
		{0x8d, 0, 0xa0, 0x4c, 0, 0x80},
		{0xa9, 0x60, 0x9d, 0, 3, 0x4c, 0, 0xe2},
		{0xa9, 0x60, 0x8d, 0, 0xb, 0x4c, 0, 0xe2},
	} {
		reset := append(ramPrefixInitializer(0x300, code), 0x60)
		_, ex := exploreTestCart(t, ramInterruptTestCart(0x300, reset), mapper.ExplorationHints{})
		assert.Empty(t, ex.ramInterrupts)
		assert.Empty(t, ex.ramInterruptEntries())
	}
}

func ramPrefixInitializer(entry uint16, code []byte) []byte {
	reset := make([]byte, 0, 5*len(code))
	for i, value := range code {
		address := entry + uint16(i)
		reset = append(reset, 0xa9, value, 0x8d, byte(address), byte(address>>8))
	}

	return reset
}
