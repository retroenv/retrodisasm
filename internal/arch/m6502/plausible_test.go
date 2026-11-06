package m6502

import (
	"bytes"
	"slices"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestPlausibleCodeFollowsDirectJumps(t *testing.T) {
	tests := []struct {
		name   string
		entry  []byte
		target []byte
		want   bool
	}{
		{
			name:   "jump to data",
			entry:  []byte{0x4c, 0, 0x81},
			target: []byte{0x00},
		},
		{
			name:   "jump chain to unofficial opcode",
			entry:  []byte{0x4c, 0, 0x81},
			target: []byte{0x4c, 3, 0x81, 0x02},
		},
		{
			name:   "jump to code",
			entry:  []byte{0x4c, 0, 0x81},
			target: []byte{0xa9, 1, 0x60},
			want:   true,
		},
		{
			name:   "jump loop",
			entry:  []byte{0x4c, 0, 0x81},
			target: []byte{0x4c, 0, 0x80},
			want:   true,
		},
		{
			name:  "indirect jump",
			entry: []byte{0x6c, 0, 2},
			want:  true,
		},
		{
			name:  "bank switch before jump",
			entry: []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 0, 0x81},
			want:  true,
		},
		{
			name:  "call can change jump mapping",
			entry: []byte{0x20, 0, 0xe0, 0x4c, 0, 0x81},
			want:  true,
		},
		{
			name:  "jump to cartridge ram",
			entry: []byte{0x4c, 0, 0x60},
			want:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPlausibleCode(t, tt.entry, tt.target, tt.want)
		})
	}
}

func TestExploreUnknownBankSkipsJumpToData(t *testing.T) {
	cart := mmc3TestCart([]byte{
		0xa9, 0, 0x8d, 0, 0x80,
		0x4c, 0, 0x80,
	})
	copy(cart.PRG[2*0x2000:], []byte{0x4c, 0, 0x81})
	copy(cart.PRG[2*0x2000+0x100:], []byte{0xa9, 1, 0x60})
	copy(cart.PRG[3*0x2000:], []byte{0x4c, 0, 0x81})

	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(2*0x2000), 0x8000))
	assert.False(t, markedEntry(mem, ex, lowerBank(3*0x2000), 0x8000))
}

func TestPlausibleCodeJumpMappingBoundaries(t *testing.T) {
	for _, store := range [][]byte{
		{0x8d, 0, 0xa0}, // STA $A000.
		{0x8e, 0, 0xa0}, // STX $A000.
		{0x8c, 0, 0xa0}, // STY $A000.
		{0x9d, 0, 0xa0}, // STA $A000,X.
		{0x91, 0},       // STA ($00),Y.
	} {
		store = append(store, 0x4c, 0, 0x81)
		assertPlausibleCode(t, store, nil, true)
	}
	// A RAM write does not change the jump mapping.
	assertPlausibleCode(t, []byte{0x8d, 0, 2, 0x4c, 0, 0x81}, nil, false)
	// Another CPU window can depend on a different bank guess.
	assertPlausibleCode(t, []byte{0x4c, 0, 0xa0}, nil, true)
}

func TestPlausibleCodeChecksBranchTargets(t *testing.T) {
	// The fall-through path returns, but the branch reaches data.
	assertPlausibleCode(t, []byte{0xd0, 1, 0x60, 0x00}, nil, false)
	assertPlausibleCode(t, []byte{0xd0, 1, 0x60, 0xa9, 1, 0x60}, nil, true)
	// A loop must not exceed the instruction budget.
	assertPlausibleCode(t, []byte{0xd0, 0xfe, 0x60}, nil, true)
	assertPlausibleCode(t, []byte{0xd0, 0xfe, 0x00}, nil, false)
}

func TestPlausibleCodeChecksFallThroughFirst(t *testing.T) {
	// PHP and BMI $8010. The branch target is valid code that is longer than
	// the instruction budget.
	entry := slices.Concat([]byte{0x08, 0x30, 0x0d}, make([]byte, 0x0d),
		bytes.Repeat([]byte{0xea}, plausibleInstructions+8), []byte{0x60})

	// ORA #$08 and the unofficial opcode $04 follow the branch.
	copy(entry[3:], []byte{0x09, 0x08, 0x04, 0x08})
	assertPlausibleCode(t, entry, nil, false)

	// RTS follows the branch.
	copy(entry[3:], []byte{0x09, 0x08, 0x60, 0x00})
	assertPlausibleCode(t, entry, nil, true)
}

func TestPlausibleCodeRejectsLongPointerDataPrefix(t *testing.T) {
	// A table of $80xx pointers can decode as a sequence of indirect stores.
	// The first invalid opcode can occur after the first 16 instructions.
	data := bytes.Repeat([]byte{0x81, 0x80}, 18)
	data = append(data, 0x02)
	assertPlausibleCode(t, data, nil, false)
}

func TestPlausibleCodeKeepsBankResultsSeparate(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, []byte{0xa9, 1, 0x60})
	copy(cart.PRG[0x2000:], []byte{0x02})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	code, handled := mem.Write(mem.PowerOn(), 0xa000, 0)
	assert.True(t, handled)
	data, handled := mem.Write(code, 0xa000, 1)
	assert.True(t, handled)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	for range 2 {
		assert.True(t, ex.plausibleCode(code, 0x8000))
		assert.False(t, ex.plausibleCode(data, 0x8000))
		assert.False(t, ex.plausibleCode(code, 0x8003))
	}
}

func assertPlausibleCode(t *testing.T, entry, target []byte, want bool) {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG, entry)
	copy(cart.PRG[0x100:], target)
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	assert.Equal(t, want, ex.plausibleCode(mem.Snapshot(), 0x8000))
}
