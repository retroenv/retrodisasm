package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

const (
	interruptFlowHandler    = 0xe100
	interruptFlowDispatcher = 0xe300
	interruptFlowPointer    = 0x310
	interruptFlowTarget     = 0x8000
	interruptFlowBank       = 2
	interruptFlowControl    = 0xa000
	interruptFlowMarker     = 0x10
)

func TestInterruptPointerFollowsConditionalDispatcher(t *testing.T) {
	for _, pointer := range []uint16{0xff, interruptFlowPointer, 0xb10, 0x6010} {
		for _, branch := range []byte{0x10, 0x30, 0x50, 0x70, 0x90, 0xb0, 0xd0, 0xf0} {
			for _, transfer := range []byte{0x20, 0x4c} {
				t.Run(fmt.Sprintf("%04X/%02X/%02X", pointer, branch, transfer), func(t *testing.T) {
					cart := interruptFlowCart(pointer)
					copy(cart.PRG[interruptFlowHandler:], []byte{
						0x48, 0x8a, 0x48, 0x98, 0x48, 0xa5, 0x21, branch, 8,
						0xa9, interruptFlowBank, 0x8d, 0, byte(interruptFlowControl >> 8),
						transfer, 0, 0xe3, 0x40,
					})
					mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
					assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), interruptFlowTarget))
					assert.Len(t, ex.indirectInterrupts, 1)
					fresh := false
					for loc, regs := range ex.seen {
						if loc.pc == interruptFlowTarget && mem.Mapping(loc.state)[4] == 0x4000 {
							assert.True(t, loc.speculative)
						}
						if loc.pc == interruptFlowHandler && loc.context == rootContext && loc.speculative {
							fresh = true
							assert.False(t, regs.a.known())
							assert.False(t, regs.x.known())
							assert.False(t, regs.y.known())
							assert.False(t, regs.ram.read(interruptFlowMarker).known())
						}
					}

					assert.True(t, fresh)
				})
			}
		}
	}
}

func TestInterruptPointerFollowsTakenBranch(t *testing.T) {
	cart := interruptFlowCart(interruptFlowPointer)
	copy(cart.PRG[interruptFlowHandler:], []byte{
		0xa5, 0x21, 0xd0, 1, 0x40,
		0xa9, interruptFlowBank, 0x8d, 0, byte(interruptFlowControl >> 8), 0x20, 0, 0xe3, 0x40,
	})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), interruptFlowTarget))
}

func TestInterruptPointerKeepsBothConditionalDispatchers(t *testing.T) {
	cart := interruptFlowCart(interruptFlowPointer)
	copy(cart.PRG[0xe020:], []byte{
		0xa9, 0x10, 0x8d, 0x20, 3, 0xa9, 0x80, 0x8d, 0x21, 3, 0x60,
	})
	reset := interruptFlowReset(interruptFlowPointer)
	reset = append(reset[:len(reset)-1], 0x20, 0x20, 0xe0, 0x60)
	copy(cart.PRG[0xe000:], reset)
	copy(cart.PRG[interruptFlowHandler:], []byte{
		0xa5, 0x21, 0xf0, 9,
		0xa9, interruptFlowBank, 0x8d, 0, 0xa0, 0x20, 0, 0xe3, 0x40,
		0xa9, 3, 0x8d, 0, 0xa0, 0x20, 0x20, 0xe3, 0x40,
	})
	copy(cart.PRG[0xe320:], []byte{0x6c, 0x20, 3})
	copy(cart.PRG[0x6010:], []byte{0xa9, 0x43, 0x60})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), interruptFlowTarget))
	assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), interruptFlowTarget+0x10))
	assert.Len(t, ex.indirectInterrupts, 2)
}

func TestInterruptPointerReplaysHandlerWrites(t *testing.T) {
	cart := interruptFlowCart(interruptFlowPointer)
	copy(cart.PRG[interruptFlowHandler:], []byte{
		0xad, 0x16, 0x40, 0x8d, 0x10, 3, 0x8d, 0x11, 3,
		0xa9, interruptFlowBank, 0x8d, 0, 0xa0, 0x20, 0, 0xe3, 0x40,
	})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), interruptFlowTarget))
}

func TestInterruptPointerUsesDispatcherReturnAddress(t *testing.T) {
	cart := interruptFlowCart(interruptFlowPointer)
	copy(cart.PRG[interruptFlowHandler:], []byte{0xa9, 0, 0x48, 0x20, 0, 0x80, 0x40})
	copy(cart.PRG, []byte{0x68, 0x29, 0x0f, 0x8d, 0, 0xa0, 0x40})
	copy(cart.PRG[0xa006:], []byte{0x6c, 0x10, 3})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	state, handled := mem.Write(mem.PowerOn(), interruptFlowControl, 0)
	assert.True(t, handled)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	pointers := ex.interruptPointerCandidates(state, interruptFlowHandler)
	assert.Len(t, pointers, 1)
	assert.Equal(t, uint16(interruptFlowPointer), pointers[0].address)
}

func TestInterruptPointerCallInvalidatesOnlyStackRAM(t *testing.T) {
	for _, test := range []struct {
		address uint16
		want    bool
	}{
		{
			address: 0x100,
		},
		{
			address: 0x20,
			want:    true,
		},
		{
			address: 0x6100,
			want:    true,
		},
	} {
		t.Run(fmt.Sprintf("%04X", test.address), func(t *testing.T) {
			cart := interruptFlowCart(interruptFlowPointer)
			copy(cart.PRG[interruptFlowHandler:], []byte{
				0xa9, interruptFlowBank, 0x8d, byte(test.address), byte(test.address >> 8),
				0x20, 0, 0xe3, 0x40,
			})
			copy(cart.PRG[interruptFlowDispatcher:], []byte{
				0xad, byte(test.address), byte(test.address >> 8),
				0x8d, 0, 0xa0, 0x6c, 0x10, 3,
			})
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			pointers := ex.interruptPointerCandidates(mem.PowerOn(), interruptFlowHandler)
			assert.Equal(t, test.want, len(pointers) == 1)
		})
	}
}

func TestInterruptPointerStopsAtUnsupportedCallPaths(t *testing.T) {
	for _, test := range []struct {
		name    string
		handler []byte
		helper  []byte
	}{
		{
			name:    "absolute loop",
			handler: []byte{0x4c, 0, 0xe1},
		},
		{
			name:    "recursive call",
			handler: []byte{0x20, 0, 0xe1},
		},
		{
			name:    "return continuation",
			handler: []byte{0x20, 0, 0xe3, 0x6c, 0x10, 3},
			helper:  []byte{0x60},
		},
		{
			name:    "unknown bank in dispatcher",
			handler: []byte{0x20, 0, 0xe3, 0x40},
			helper:  []byte{0x8d, 0, 0xa0, 0x6c, 0x10, 3},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := interruptFlowCart(interruptFlowPointer)
			copy(cart.PRG[interruptFlowHandler:], test.handler)
			copy(cart.PRG[interruptFlowDispatcher:], test.helper)
			mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
			assert.Empty(t, ex.indirectInterrupts)
			assert.False(t, markedEntry(mem, ex, lowerBank(0x4000), interruptFlowTarget))
		})
	}
}

func interruptFlowCart(pointer uint16) *cartridge.Cartridge {
	cart := ramInterruptTestCart(interruptFlowHandler, interruptFlowReset(pointer))
	copy(cart.PRG[interruptFlowDispatcher:], []byte{0x6c, byte(pointer), byte(pointer >> 8)})
	copy(cart.PRG[0x4000:], []byte{0xa9, 1, 0x60})

	return cart
}

func interruptFlowReset(pointer uint16) []byte {
	high := samePageNext(pointer)

	return []byte{
		0xa9, 0, 0x8d, byte(pointer), byte(pointer >> 8),
		0xa9, 0x80, 0x8d, byte(high), byte(high >> 8),
		0xa9, 0x42, 0x85, interruptFlowMarker, 0xa2, 0x55, 0xa0, 0xaa, 0x60,
	}
}
