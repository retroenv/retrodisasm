package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestSpeculativeContinuationRequiresEvidenceForErasedTail(t *testing.T) {
	const (
		start = 0xe100
		tail  = start + 4
	)

	for _, kind := range []string{"guessed", "primary", "entry hint", "tail hint", "execution", "exploration", "mixed"} {
		t.Run(kind, func(t *testing.T) {
			cart := newBankedCartridge(mmc2Mapper)
			copy(cart.PRG[start:], []byte{0xa9, 1, 0x85, 0x10})
			for address := tail; address < 0xfffa; address++ {
				cart.PRG[address] = 0xff
			}
			if kind == "mixed" {
				copy(cart.PRG[tail:], []byte{0xff, 0, 2, 0x60})
			}

			dis := newNESTestProgram(t, cart)
			setEmptyExploration(dis)
			switch kind {
			case "entry hint":
				dis.mapper.OffsetInfo(start).CodeHint = program.CodeOffset

			case "tail hint":
				dis.mapper.OffsetInfo(tail).CodeHint = program.CodeOffset

			case "execution":
				dis.executed = &executedCode{opcodes: set.NewFromSlice([]int{tail})}

			case "exploration":
				key := codeKey(tail, tail)
				dis.explored.Add(key)
				dis.knownExplored.Add(key)
			}

			if kind == "primary" {
				dis.AddAddressToParse(start, start, 0, nil, false)
				assert.NoError(t, dis.followExecutionFlow(t.Context()))
			} else {
				assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{start}))
			}

			assert.Equal(t, kind != "guessed", dis.mapper.OffsetInfo(tail).IsType(program.CodeAsData))
			assert.Equal(t, "lda #$01", dis.mapper.OffsetInfo(start).Code)
		})
	}
}
