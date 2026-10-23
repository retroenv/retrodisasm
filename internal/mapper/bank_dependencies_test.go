package mapper

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestReadDependenciesMatchBankEnumeration(t *testing.T) {
	for _, number := range []uint16{0, 1, 2, 3, 4, 7, 9, 10, 66} {
		t.Run(strconv.Itoa(int(number)), func(t *testing.T) {
			size := 0x10000
			if number == 0 || number == 3 {
				size = 0x8000
			}
			mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
				Mapper: number,
				PRG:    make([]byte, size),
			})
			assert.NoError(t, err)
			for _, base := range dependencyStates(mem, number) {
				for mask := range 256 {
					state := base
					state.unknown = byte(mask)
					state.inherited = byte(mask) & mem.layout.InheritRegisters()
					for _, address := range []uint16{0, 0x2002, 0x6000, 0x7fff, 0x8000, 0x9fff, 0xa000, 0xbfff, 0xc000, 0xdfff, 0xe000, 0xffff} {
						var want uint8
						for _, candidate := range mem.ResolveState(state, address) {
							want |= state.inherited &^ candidate.unknown
						}
						assert.Equal(t, want, mem.Depends(state, address))
					}
				}
			}
		})
	}
}

func TestReadDependenciesDoNotAllocate(t *testing.T) {
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x80000),
	})
	assert.NoError(t, err)
	state := mem.Inherit(mem.PowerOn(), 0)
	allocations := testing.AllocsPerRun(100, func() {
		for _, address := range []uint16{0x2002, 0x8000, 0xa000, 0xc000, 0xe000} {
			mem.Depends(state, address)
		}
	})
	assert.Equal(t, float64(0), allocations)
}

func dependencyStates(mem *Mapper, number uint16) []Snapshot {
	states := []Snapshot{mem.PowerOn(), mem.layout.Seed(0), mem.layout.Seed(mem.layout.SeedCount() - 1)}
	if number == 1 {
		for _, mode := range []byte{0, 4, 8, 12} {
			states = append(states, mem.PowerOn().with(mmc1Control, mode).with(mmc1PRG, 3))
		}
	}
	return states
}
