package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExploreForwardLoopExitKeepsTableIndex(t *testing.T) {
	for _, test := range []struct {
		name string
		tail bool
	}{
		{
			name: "return",
		},
		{
			name: "tail return",
			tail: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			mem, ex := exploreTestCart(t, loopExitCart(test.tail), mapper.ExplorationHints{})
			assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
			assert.True(t, markedEntry(mem, ex, lowerBank(0x6000), 0x8000))
		})
	}
}

func TestForwardLoopExitRequiresEnclosingLoop(t *testing.T) {
	for _, test := range []struct {
		name string
		body []byte
		exit []byte
		want bool
	}{
		{
			name: "enclosing loop",
			body: []byte{0xc8, 0xd0, 0xfb},
			want: true,
		},
		{
			name: "later loop",
			body: []byte{0xc8, 0xd0, 0xfd},
		},
		{
			name: "forward branch",
			body: []byte{0xc8, 0xd0, 2},
		},
		{
			name: "call",
			body: []byte{0x20, 0, 0xe1, 0xd0, 0xfb},
		},
		{
			name: "return",
			body: []byte{0x60},
		},
		{
			name: "unindexed exit",
			body: []byte{0xc8, 0xd0, 0xfb},
			exit: []byte{0xa9, 0},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: 9,
				PRG:    make([]byte, 0x10000),
			}
			copy(cart.PRG[0xe002:], test.body)
			copy(cart.PRG[0xe012:], []byte{0xb1, 0x10, 0x85, 0x12, 0xc8, 0xb1, 0x10, 0x85, 0x13})
			if len(test.exit) != 0 {
				copy(cart.PRG[0xe012:], test.exit)
			}
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			loc := flowLocation{
				state: mem.Snapshot(),
				pc:    0xe000,
			}
			next := loc
			next.pc += 2
			branch := flowInstruction{
				op:      cpu6502.Opcodes[0xb0],
				operand: 0x10,
				size:    2,
			}
			assert.Equal(t, test.want, ex.forwardLoopExit(loc, next, branch))
		})
	}
}

func TestLoopPointerExit(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{
			name: "indirect Y",
			code: []byte{0xb1, 0x10, 0x85, 0x12, 0xc8, 0xb1, 0x10, 0x85, 0x13},
		},
		{
			name: "indirect X",
			code: []byte{0xa1, 0x10, 0x85, 0x12, 0xe8, 0xa1, 0x10, 0x85, 0x13},
		},
		{
			name: "split Y tables",
			code: []byte{0xb9, 0, 0xe2, 0x85, 0x12, 0xb9, 0, 0xe3, 0x85, 0x13},
		},
		{
			name: "absolute X",
			code: []byte{0xbd, 0, 0xe2, 0x85, 0x12, 0xe8, 0xbd, 0, 0xe2, 0x85, 0x13},
		},
		{
			name: "CPU RAM mirrors",
			code: []byte{0xb1, 0x10, 0x8d, 0x12, 8, 0xc8, 0xb1, 0x10, 0x85, 0x13},
		},
		{
			name: "cartridge RAM",
			code: []byte{0xb1, 0x10, 0x8d, 0, 0x60, 0xc8, 0xb1, 0x10, 0x8d, 1, 0x60},
		},
		{
			name: "page wrap",
			code: []byte{0xb1, 0x10, 0x85, 0xff, 0xc8, 0xb1, 0x10, 0x85, 0},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertLoopPointerExit(t, test.code, true)
		})
	}
}

func TestLoopPointerExitRejectsUnmatchedBytes(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{
			name: "different index step",
			code: []byte{0xb1, 0x10, 0x85, 0x12, 0xe8, 0xb1, 0x10, 0x85, 0x13},
		},
		{
			name: "different load indexes",
			code: []byte{0xb9, 0, 0xe2, 0x85, 0x12, 0xbd, 0, 0xe3, 0x85, 0x13},
		},
		{
			name: "separate RAM bytes",
			code: []byte{0xb1, 0x10, 0x85, 0x12, 0xc8, 0xb1, 0x10, 0x85, 0x14},
		},
		{
			name: "I/O store",
			code: []byte{0xb1, 0x10, 0x8d, 0, 0x20, 0xc8, 0xb1, 0x10, 0x85, 0x13},
		},
		{
			name: "incomplete pair",
			code: []byte{0xb1, 0x10, 0x85, 0x12, 0x60},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertLoopPointerExit(t, test.code, false)
		})
	}
}

func loopExitCart(tail bool) *cartridge.Cartridge {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x10,
		0xa9, 0xe2, 0x85, 0x11,
		0xa9, 0, 0x85, 0x12,
		0xa9, 0xe4, 0x85, 0x13,
		0x20, 0, 0xe1,
		0x20, 0x80, 0xe1,
		0x6c, 0x12, 0,
	})
	// An unknown bit can select the first pointer before the loop changes Y.
	// The loop merge must not remove this exit's known table index.
	copy(cart.PRG[0xe100:], []byte{
		0xa0, 0,
		0xad, 0x40, 6, 0x0a, 0xb0, 8,
		0xc8, 0xc8, 0x98, 0xc9, 4, 0xd0, 0xf3, 0x60,
		0xb1, 0x10, 0x85, 0x12, 0xc8,
		0xb1, 0x10, 0x85, 0x13, 0x60,
	})
	copy(cart.PRG[0xe200:], []byte{0, 0xe3, 0, 0xe4})
	copy(cart.PRG[0xe300:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	copy(cart.PRG[0xe400:], []byte{0xa9, 3, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	cart.PRG[0xe180] = 0x60
	cart.PRG[0xc180] = 0x60
	if tail {
		copy(cart.PRG[0xe119:], []byte{0x4c, 0x80, 0xc1})
	}
	return cart
}

func assertLoopPointerExit(t *testing.T, code []byte, want bool) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], code)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	assert.Equal(t, want, ex.loopPointerExit(mem.Snapshot(), 0xe000))
}
