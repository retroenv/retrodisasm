package mapper

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMAndIOHaveNoPRGBankDependencies(t *testing.T) {
	for _, number := range []uint16{0, 1, 2, 3, 4, 7, 9, 10, 66} {
		t.Run(strconv.Itoa(int(number)), func(t *testing.T) {
			mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
				Mapper: number,
				PRG:    make([]byte, 0x8000),
			})
			assert.NoError(t, err)
			state := mem.Inherit(mem.PowerOn(), 0)
			for _, address := range []uint16{0, 0xff, 0x800, 0x2000, 0x2002, 0x4000, 0x4016, 0x6000, 0x7fff} {
				assert.Equal(t, uint8(0), mem.Depends(state, address))
				assert.Empty(t, mem.ResolveState(state, address))
			}
			assert.NotEmpty(t, mem.ResolveState(state, 0x8000))
		})
	}
}
