package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/assert"
)

func TestMergerUsesQualityWithoutLosingDecodedInstructions(t *testing.T) {
	for _, test := range []struct {
		name     string
		extra    bool
		raw      bool
		known    int
		hints    int
		expected uint16
	}{
		{
			name:     "same decoded code",
			expected: 0xa000,
		},
		{
			name:     "decoded instruction would be lost",
			extra:    true,
			expected: 0x8000,
		},
		{
			name:     "raw bytes cannot replace decoded code",
			extra:    true,
			raw:      true,
			expected: 0x8000,
		},
		{
			name:     "known bank has priority",
			known:    1,
			expected: 0x8000,
		},
		{
			name:     "execution has priority",
			hints:    1,
			expected: 0x8000,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			low, high, data := qualityMergeViews()
			if test.extra {
				setCode(low.PRG[0], 5, "nop", 1)
			}
			if test.raw {
				high.PRG[0].Offsets[5].SetType(program.CodeAsData)
			}
			merger := newProgramMerger()
			merger.add(low, viewKey(0, 0x8000), test.known, test.hints)
			merger.add(high, viewKey(0, 0xa000), 0, 0)
			result := merger.result(data)
			assert.Equal(t, test.expected, result.PRG[0].BaseAddress)
		})
	}
}

func qualityMergeViews() (*program.Program, *program.Program, []byte) {
	data := []byte{0x4c, 0x06, 0x80, 0x60, 0x02, 0xea, 0x00}
	low := mergeProgram(mergeBank(0, 0x8000, 0, data))
	high := mergeProgram(mergeBank(0, 0xa000, 0, data))
	for _, app := range []*program.Program{low, high} {
		setCode(app.PRG[0], 0, "jmp $8006", 3)
		setCode(app.PRG[0], 3, "rts", 1)
	}

	return low, high, data
}
