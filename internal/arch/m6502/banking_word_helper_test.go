package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

type ramHelperKindTest struct {
	name   string
	code   []byte
	callee []byte // code at $E500
	want   ramHelperKind
}

func TestRAMHelperKinds(t *testing.T) {
	testRAMHelperKinds(t, []ramHelperKindTest{
		{
			name: "bank store",
			code: []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x60},
			want: bankInputHelper,
		},
		{
			name: "pointer advance with carry",
			code: []byte{0x98, 0x18, 0x65, 0x79, 0x85, 0x79, 0x90, 2, 0xe6, 0x7a, 0x60},
			want: wordInputHelper,
		},
		{
			name: "word increment",
			code: []byte{0xe6, 0x1f, 0xd0, 2, 0xe6, 0x20, 0x60},
			want: wordInputHelper,
		},
		{
			name: "word decrement",
			code: []byte{0xa5, 0x1f, 0xd0, 2, 0xc6, 0x20, 0xc6, 0x1f, 0x60},
			want: wordInputHelper,
		},
		{
			name: "single counter",
			code: []byte{0xe6, 0x1f, 0x60},
		},
		{
			name: "single byte arithmetic",
			code: []byte{0x18, 0x65, 0x10, 0x85, 0x11, 0x60},
		},
		{
			name: "branch before bank store",
			code: []byte{0xd0, 0, 0x8d, 0, 0xa0, 0x60},
		},
	})
}

// TestCallAndJumpHelperKinds checks helpers that end with a call or with a
// jump through a pointer.
func TestCallAndJumpHelperKinds(t *testing.T) {
	testRAMHelperKinds(t, []ramHelperKindTest{
		{
			name: "far call after bank store",
			code: []byte{0xa5, 0x10, 0x8d, 0, 0xa0, 0x20, 0x00, 0xe5, 0x60},
			want: bankInputHelper,
		},
		{
			name: "call without bank store",
			code: []byte{0xa5, 0x10, 0x85, 0x11, 0x20, 0x00, 0xe5, 0x60},
		},
		{
			name: "far call after branch",
			code: []byte{0xd0, 0, 0x8d, 0, 0xa0, 0x20, 0x00, 0xe5, 0x60},
		},
		{
			name: "jump through RAM pointer",
			code: []byte{0x6c, 0x53, 0x03},
			want: jumpInputHelper,
		},
		{
			name: "bank store and jump through RAM pointer",
			code: []byte{0x8d, 0, 0xa0, 0x6c, 0x53, 0x03},
			want: bankInputHelper | jumpInputHelper,
		},
		{
			name: "jump through ROM pointer",
			code: []byte{0x6c, 0x00, 0xe6},
		},
	})
}

// TestStackSaveHelperKinds checks helpers that store X or Y in RAM.
func TestStackSaveHelperKinds(t *testing.T) {
	testRAMHelperKinds(t, []ramHelperKindTest{
		{
			name: "stack pointer and index stores",
			code: []byte{0x8e, 0x03, 0x03, 0x8c, 0x04, 0x03, 0xba, 0x86, 0x21, 0x60},
			want: stackSaveHelper,
		},
		{
			name: "index stores without stack pointer",
			code: []byte{0x8e, 0x03, 0x03, 0x8c, 0x04, 0x03, 0x60},
		},
		{
			name: "index store to bank register",
			code: []byte{0x8e, 0, 0xa0, 0x60},
			want: bankInputHelper,
		},
		{
			name: "accumulator store",
			code: []byte{0x85, 0x10, 0x60},
		},
		{
			name: "index store before call",
			code: []byte{0x86, 0x10, 0x20, 0x00, 0xe5, 0x60},
		},
	})
}

// TestNestedBankHelperKinds checks helpers that call a bank helper.
func TestNestedBankHelperKinds(t *testing.T) {
	bankStore := []byte{0x09, 0x30, 0x8d, 0, 0xa0, 0x60} // ora #$30, sta $A000, rts
	testRAMHelperKinds(t, []ramHelperKindTest{
		{
			name:   "call to bank helper",
			code:   []byte{0x4a, 0x4a, 0x20, 0x00, 0xe5, 0x60},
			callee: bankStore,
			want:   bankInputHelper,
		},
		{
			name:   "RAM load before call to bank helper",
			code:   []byte{0x48, 0xad, 0x03, 0x02, 0x20, 0x00, 0xe5, 0x68, 0x60},
			callee: bankStore,
		},
		{
			name:   "constant before call to bank helper",
			code:   []byte{0xa9, 0x12, 0x20, 0x00, 0xe5, 0x60},
			callee: bankStore,
		},
		{
			name:   "call to other helper",
			code:   []byte{0x4a, 0x20, 0x00, 0xe5, 0x60},
			callee: []byte{0x85, 0x10, 0x60},
		},
		{
			name: "call to itself",
			code: []byte{0x4a, 0x20, 0x00, 0xe4, 0x60},
		},
	})
}

func testRAMHelperKinds(t *testing.T, tests []ramHelperKindTest) {
	t.Helper()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cart := inlineReaderCartridge(0xe000, nil)
			copy(cart.PRG[0xe400:], test.code)
			copy(cart.PRG[0xe500:], test.callee)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			assert.Equal(t, test.want, ex.ramInputKind(callEntry{
				state: mem.PowerOn(),
				pc:    0xe400,
			}))
		})
	}
}
