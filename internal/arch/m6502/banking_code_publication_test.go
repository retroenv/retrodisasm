package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestExplorationDoesNotPublishStoppedUnofficialCode(t *testing.T) {
	for _, test := range []struct {
		name        string
		branch      bool
		hinted      bool
		stop        bool
		speculative bool
		want        bool
	}{
		{
			name: "sequential stop",
			stop: true,
		},
		{
			name:   "branch entry",
			branch: true,
			stop:   true,
			want:   true,
		},
		{
			name:   "code hint",
			hinted: true,
			stop:   true,
			want:   true,
		},
		{
			name: "unofficial enabled",
			want: true,
		},
		{
			name:        "speculative branch",
			branch:      true,
			speculative: true,
		},
		{
			name:        "speculative hinted code",
			hinted:      true,
			speculative: true,
			want:        true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ex := publicationExplorer(t, test.stop, test.hinted)
			loc := flowLocation{
				context:     0,
				state:       ex.mem.PowerOn(),
				pc:          0xe100,
				branch:      test.branch,
				speculative: test.speculative,
			}
			ex.enqueueResolved(loc, registers{})
			assert.NoError(t, ex.explore(t.Context()))
			checkPublishedCode(t, ex, loc, test.want)
		})
	}
}

func checkPublishedCode(t *testing.T, ex *mappingExplorer, loc flowLocation, want bool) {
	t.Helper()
	entry := callEntry{
		state:       loc.state,
		pc:          loc.pc,
		speculative: loc.speculative,
	}
	assert.Equal(t, want, ex.exploredCode().Contains(entry))
	ex.summaries[0].obsolete = true
	ex.retireAnalyses()
	assert.Empty(t, ex.seen)
	assert.Equal(t, want, ex.exploredCode().Contains(entry))
}

func TestSpeculativeSequentialUnofficialCodeIsAllowed(t *testing.T) {
	ex := publicationExplorer(t, false, false)
	loc := flowLocation{
		context:     0,
		state:       ex.mem.PowerOn(),
		pc:          0xe100,
		speculative: true,
	}
	ex.enqueueResolved(loc, registers{})
	assert.NoError(t, ex.explore(t.Context()))
	checkPublishedCode(t, ex, loc, true)
}

func publicationExplorer(t *testing.T, stop, hinted bool) *mappingExplorer {
	t.Helper()
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe100:], []byte{0x83, 0x01, 0x4c, 0x02, 0xe1})
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	hints := mapper.ExplorationHints{}
	if hinted {
		hints.CodeHint = func(uint16) program.OffsetType {
			return program.CodeOffset
		}
	}

	ex := newMappingExplorer(mem, hints, stop)
	ex.summaries = []*callSummary{{entry: 0xe100}}
	return ex
}
