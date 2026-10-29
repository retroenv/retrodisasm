package disasm

import (
	"context"
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/assert"
)

type limitedRoundArchitecture struct {
	architecture

	explorer  mappingExplorer
	rounds    int
	entries   []mapper.Entry
	weakEntry uint16
}

func (ar *limitedRoundArchitecture) ExploreMappings(ctx context.Context, mem *mapper.Mapper,
	hints mapper.ExplorationHints) (mapper.Exploration, error) {

	ar.rounds++
	ar.entries = append(ar.entries, hints.Entries...)
	result, err := ar.explorer.ExploreMappings(ctx, mem, hints)
	if err != nil {
		return mapper.Exploration{}, fmt.Errorf("exploring test mappings: %w", err)
	}
	result.Limited = true
	if ar.weakEntry != 0 {
		for i := range result.Views {
			result.Views[i].Speculative = append(result.Views[i].Speculative, ar.weakEntry)
		}
	}
	return result, nil
}

func TestLimitedMappingRoundStopsWithOnlySpeculativeDestinations(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xe100:], []byte{
		0xa6, 0x10, 0xbd, 2, 0xe2, 0x48, 0xbd, 0, 0xe2, 0x48, 0x60,
	})
	copy(cart.PRG[0xe200:], []byte{0xff, 0x0f, 0xe2, 0xe3})
	cart.PRG[0xe300] = 0x60
	cart.PRG[0xe310] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})

	dis := newNESTestProgram(t, cart)
	ar := &limitedRoundArchitecture{
		architecture: dis.arch,
		explorer:     dis.arch.(mappingExplorer),
		weakEntry:    0xe100,
	}
	dis.arch = ar
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, 1, ar.rounds)
	assert.Empty(t, ar.entries)
	assert.Equal(t, "rts", app.PRG[7].Offsets[0x310].Code)
}

func TestLimitedMappingRoundFollowsNewDestinations(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x40})
	copy(cart.PRG[0xe100:], []byte{
		0xa6, 0x10, 0xbd, 2, 0xe2, 0x48, 0xbd, 0, 0xe2, 0x48, 0x60,
	})
	copy(cart.PRG[0xe200:], []byte{0xff, 0x0f, 0xe2, 0xe3})
	copy(cart.PRG[0xe300:], []byte{0xa9, 1, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0xe310] = 0x60
	copy(cart.PRG[0x2000:], []byte{0xa9, 0x42, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := newNESTestProgram(t, cart)
	ar := &limitedRoundArchitecture{
		architecture: dis.arch,
		explorer:     dis.arch.(mappingExplorer),
	}
	dis.arch = ar
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.True(t, ar.rounds > 1)
	assert.True(t, ar.rounds <= mappingRoundLimit)
	assert.NotEmpty(t, ar.entries)
	assert.Equal(t, "lda #$42", app.PRG[1].Offsets[0].Code)
}

func TestLimitedMappingRoundStopsWithoutNewDestinations(t *testing.T) {
	cart := newBankedCartridge(mmc2Mapper)
	cart.PRG[0xe000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := newNESTestProgram(t, cart)
	ar := &limitedRoundArchitecture{
		architecture: dis.arch,
		explorer:     dis.arch.(mappingExplorer),
	}
	dis.arch = ar
	_, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, 1, ar.rounds)
	assert.Empty(t, ar.entries)
}

func TestMappingRoundHasNextEntries(t *testing.T) {
	tests := []struct {
		name    string
		entries []mapper.Entry
		want    bool
	}{
		{
			name: "empty",
		},
		{
			name: "speculative",
			entries: []mapper.Entry{
				{
					Speculative: true,
				},
			},
		},
		{
			name: "primary",
			entries: []mapper.Entry{
				{
					Speculative: true,
				},
				{},
			},
			want: true,
		},
		{
			name: "interrupt",
			entries: []mapper.Entry{
				{
					Speculative: true,
					Vector:      0xfffa,
				},
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mappingRoundHasNextEntries(tt.entries, true))
		})
	}
	assert.False(t, mappingRoundHasNextEntries(nil, false))
	assert.True(t, mappingRoundHasNextEntries(tests[1].entries, false))
}
