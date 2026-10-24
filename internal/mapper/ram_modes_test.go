package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestRAMModesPreservePermissionsAndROMState(t *testing.T) {
	mem := &Mapper{
		layout:  mmc3{size: 0x10000},
		ramSize: 0x2000,
	}
	for _, value := range []byte{0, 0x40, 0x80, 0xc0} {
		state, handled := mem.Write(mem.PowerOn(), 0xa001, value)
		assert.True(t, handled)
		modes := mem.RAMModes(state)
		assert.Equal(t, uint8(0), mem.UnknownRAMModes(modes))
		root := mem.PowerOn()
		before := mem.Mapping(root)
		replayed := mem.WithRAMModes(root, modes)
		_, want := mem.RAM(state, 0x6038)
		_, got := mem.RAM(replayed, 0x6038)
		assert.Equal(t, want, got)
		assert.Equal(t, before, mem.Mapping(replayed))
		assert.Equal(t, modes, mem.RAMModes(replayed))
		assert.Equal(t, replayed, mem.WithRAMModes(replayed, mem.RAMModes(mem.PowerOn())))
		guessed := mem.GuessRAMModes(state)
		assert.NotEqual(t, uint8(0), mem.GuessedRAMModes(guessed))
		assert.Equal(t, mem.Mapping(state), mem.Mapping(guessed))
		_, access := mem.RAM(guessed.WithoutGuesses(), 0x6038)
		assert.Equal(t, RAMUnknown, access)
	}
}

func TestRAMModesKeepKnownControls(t *testing.T) {
	mem := &Mapper{
		layout:  mmc3{size: 0x10000},
		ramSize: 0x2000,
	}
	enabled, _ := mem.Write(mem.PowerOn(), 0xa001, 0x80)
	readonly, _ := mem.Write(mem.PowerOn(), 0xa001, 0xc0)
	assert.Equal(t, readonly, mem.WithRAMModes(readonly, mem.RAMModes(enabled)))
	mem.ramSize = 0
	assert.Equal(t, uint8(0), mem.UnknownRAMModes(mem.PowerOn()))
	assert.Equal(t, mem.PowerOn(), mem.WithRAMModes(mem.PowerOn(), enabled))
}

func TestSNROMRAMModesUseRequiredCHRControls(t *testing.T) {
	mem := &Mapper{
		layout: mmc1{
			size:  0x10000,
			snrom: true,
		},
		ramSize: 0x2000,
	}
	root := mem.PowerOn()
	assert.NotEqual(t, uint8(0), mem.UnknownRAMModes(root))
	for _, state := range []Snapshot{
		root.with(mmc1RAM, 0x10),
		root.with(mmc1RAM, 0).with(mmc1RAMCHR0, 0).with(mmc1CHRMode, 0),
		root.with(mmc1RAM, 0).with(mmc1RAMCHR0, 0).with(mmc1CHRMode, 0x10).with(mmc1RAMCHR1, 0),
	} {
		modes := mem.RAMModes(state)
		assert.Equal(t, uint8(0), mem.UnknownRAMModes(modes))
		unknown := root.withUnknown(mmc1RAM)
		replayed := mem.WithRAMModes(unknown, modes)
		_, want := mem.RAM(state, 0x6038)
		_, got := mem.RAM(replayed, 0x6038)
		assert.Equal(t, want, got)
		assert.Equal(t, mem.Mapping(unknown), mem.Mapping(replayed))
	}
}
