package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

// A deferred call can identify the owner of a later guessed entry.
// Both entries must wait for primary code, then keep address order.
func TestDeferredCallPrecedesLaterGuessedOperand(t *testing.T) {
	const (
		caller        = 0xe000
		callee        = 0xa100
		operand       = callee + 3
		guessedCaller = callee + 0x100
	)

	cart := newBankedCartridge(gtromMapper)
	copy(cart.PRG[0x6000:], []byte{0x20, 0, 0xe1, 0x20, 0, 0xa1, 0x60})
	copy(cart.PRG[0x6100:], []byte{0xa9, 1, 0x8d, 0, 0x50, 0x60})
	copy(cart.PRG[0x2100:], []byte{0xa9, 0, 0x29, 0xa4, 0x60})
	copy(cart.PRG[0x2200:], []byte{0x20, 3, 0xa1, 0x60})
	dis := newNESTestProgram(t, cart)
	state, handled := dis.mapper.Write(dis.mapper.PowerOn(), 0x5000, 0)
	assert.True(t, handled)
	view := mapper.View{
		Bank:        0,
		Origin:      0x8000,
		State:       state,
		Mapping:     dis.mapper.Mapping(state),
		Handlers:    []uint16{caller},
		Calls:       []uint16{operand},
		Speculative: []uint16{operand, guessedCaller},
		Code:        []uint16{operand, guessedCaller, guessedCaller + 3},
	}
	next := newTestViewAnalysis(t, dis, view, view)
	assert.Empty(t, next.mapper.OffsetInfo(callee).Code)
	assert.NotEmpty(t, next.inferredEntries)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "and #$A4", next.mapper.OffsetInfo(callee+2).Code)
	assert.Empty(t, next.mapper.OffsetInfo(operand).Code)
	assert.False(t, next.branchDestinations.Contains(operand))
}

// A call found in guessed code must wait for the other initial paths.
func TestGuessedCallWaitsForRemainingRootPaths(t *testing.T) {
	const (
		owner   = 0xe100
		operand = owner + 3
	)

	cart := newBankedCartridge(mmc2Mapper)
	copy(cart.PRG[0xe000:], []byte{0x20, 3, 0xe1, 0x60})
	copy(cart.PRG[owner:], []byte{0xa9, 0, 0x29, 0xa4, 0x60})
	copy(cart.PRG[0xe120:], []byte{0x4c, 0, 0xe1})
	dis := newNESTestProgram(t, cart)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:        7,
		Origin:      0xe000,
		State:       state,
		Mapping:     dis.mapper.Mapping(state),
		Speculative: []uint16{0xe000, 0xe120},
	}
	next := newTestViewAnalysis(t, dis, view, view)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "and #$A4", next.mapper.OffsetInfo(owner+2).Code)
	assert.Empty(t, next.mapper.OffsetInfo(operand).Code)
	assert.False(t, next.branchDestinations.Contains(operand))
}

// A later guessed branch cannot split an instruction found in the same batch.
func TestGuessedBranchKeepsEarlierGuessedOperands(t *testing.T) {
	const (
		owner   = 0xe100
		operand = owner + 3
		branch  = 0xe150
	)

	cart := newBankedCartridge(mmc2Mapper)
	copy(cart.PRG[owner:], []byte{0xa9, 0, 0x8d, 0x2d, 7, 0x60})
	copy(cart.PRG[branch:], []byte{0xd0, 0xb1, 0x60})
	dis := newNESTestProgram(t, cart)
	state := dis.mapper.PowerOn()
	view := mapper.View{
		Bank:        7,
		Origin:      0xe000,
		State:       state,
		Mapping:     dis.mapper.Mapping(state),
		Speculative: []uint16{owner, branch},
	}
	next := newTestViewAnalysis(t, dis, view, view)
	assert.NoError(t, next.discover(t.Context()))
	assert.Equal(t, "sta a:$072D", next.mapper.OffsetInfo(owner+2).Code)
	assert.Empty(t, next.mapper.OffsetInfo(operand).Code)
	assert.False(t, next.branchDestinations.Contains(operand))
}
