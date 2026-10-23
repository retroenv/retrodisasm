package mapper

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestReadSnapshotDoesNotAllocate(t *testing.T) {
	for _, number := range []uint16{0, 1, 2, 3, 4, 7, 9, 10, 66} {
		t.Run(strconv.Itoa(int(number)), func(t *testing.T) {
			cart := &cartridge.Cartridge{
				Mapper: number,
				PRG:    make([]byte, 0x8000),
			}
			for index := range cart.PRG {
				cart.PRG[index] = byte(index / 0x2000)
			}
			mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, cart)
			assert.NoError(t, err)
			for _, state := range []Snapshot{mem.PowerOn(), mem.layout.Seed(0), mem.Inherit(mem.PowerOn(), 0)} {
				mapping := mem.Mapping(state)
				allocations := testing.AllocsPerRun(100, func() {
					for _, address := range []uint16{0, 0x7fff, 0x8000, 0x9fff, 0xa000, 0xbfff, 0xc000, 0xdfff, 0xe000, 0xffff} {
						value, known := mem.ReadSnapshot(state, address)
						physical := mapping[address/0x2000]
						if known != (physical >= 0) || known && value != byte(physical/0x2000) {
							t.Fatalf("read at $%04x: value %d, known %t, mapping %v", address, value, known, mapping)
						}
					}
				})
				assert.Equal(t, float64(0), allocations)
			}
		})
	}
}
