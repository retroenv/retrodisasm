package mapper

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestMMC2AndMMC4Mappings(t *testing.T) {
	for _, id := range []uint16{9, 10} {
		t.Run(strconv.Itoa(int(id)), func(t *testing.T) {
			mem := latchMapper(t, id, 0x20000)
			bankSize := 0x2000
			if id == 10 {
				bankSize = 0x4000
			}
			assert.Equal(t, 0x20000/bankSize, mem.StateCount())
			assert.Equal(t, busConflictNone, mem.layout.BusConflicts())
			for bank := range mem.StateCount() {
				assert.NoError(t, mem.SelectState(StateID(bank)))
				for address := 0x8000; address < 0x10000; address += 0x2000 {
					want := 0x20000 - (0x10000 - address)
					if address < 0x8000+bankSize {
						want = bank*bankSize + address - 0x8000
					}
					physical, ok := mem.Resolve(uint16(address))
					assert.True(t, ok)
					assert.Equal(t, want, physical)
				}
			}
			for bank, storage := range mem.banks {
				want := uint16(0x8000)
				if (bank+1)*bankSize > 0x20000-(0x8000-bankSize) {
					want = uint16(0x10000 - (0x20000 - bank*bankSize))
				}
				assert.Equal(t, want, storage.baseAddress)
				assert.Equal(t, bank == len(mem.banks)-1, storage.hasVectors)
			}
		})
	}
}

func TestMMC2AndMMC4Writes(t *testing.T) {
	for _, id := range []uint16{9, 10} {
		mem := latchMapper(t, id, 0x10000)
		bankSize := len(mem.banks[0].prg)
		for _, address := range []uint16{0xa000, 0xa123, 0xafff} {
			state, handled := mem.Write(mem.PowerOn(), address, 0xf3)
			assert.True(t, handled)
			assert.Equal(t, 3*bankSize, mem.Mapping(state)[4])
			partial, handled := mem.WritePartial(mem.PowerOn(), address, 3, byte(mem.StateCount()-1))
			assert.True(t, handled)
			assert.Equal(t, state, partial)
			unknown, handled := mem.WritePartial(state, address, 0, 0xf0)
			assert.True(t, handled)
			assert.Equal(t, -1, mem.Mapping(unknown)[4])
			assert.Equal(t, 0xe000, mem.Mapping(unknown)[7])
		}
		for _, address := range []uint16{0x6000, 0x8000, 0x9fff, 0xb000, 0xc000, 0xd000, 0xe000, 0xffff} {
			state, handled := mem.Write(mem.Snapshot(), address, 3)
			assert.False(t, handled)
			assert.Equal(t, mem.Snapshot(), state)
			state, handled = mem.WritePartial(state, address, 0, 0)
			assert.False(t, handled)
			assert.Equal(t, mem.Snapshot(), state)
		}
	}
}

func TestMMC2AndMMC4UnknownBank(t *testing.T) {
	for _, id := range []uint16{9, 10} {
		mem := latchMapper(t, id, 0x20000)
		power := mem.PowerOn()
		assert.Equal(t, -1, mem.Mapping(power)[4])
		assert.Equal(t, 0x1e000, mem.Mapping(power)[7])
		states := mem.ResolveState(power, 0x8000)
		assert.Len(t, states, mem.StateCount())
		for index, state := range states {
			assert.Equal(t, index*len(mem.banks[0].prg), mem.Mapping(state)[4])
		}
		assert.Equal(t, []Snapshot{power}, mem.ResolveState(power, 0xe000))
		assert.Empty(t, mem.ResolveState(power, 0x6000))
		inherited := mem.Inherit(states[3], 0)
		assert.NotEqual(t, uint8(0), mem.Depends(inherited, 0x8000))
		assert.Equal(t, uint8(0), mem.Depends(inherited, 0xe000))
		assert.Equal(t, uint8(0), mem.WriteDepends(inherited, 0xa000, 0, 0))
		assert.Equal(t, states[3], mem.Compose(states[3], inherited))
		written, _ := mem.Write(inherited, 0xa000, 2)
		assert.Equal(t, written, mem.Compose(states[3], written))
	}
}

func TestMMC2AndMMC4Sizes(t *testing.T) {
	for _, id := range []uint16{9, 10} {
		limit := 0x20000
		if id == 10 {
			limit = 0x40000
		}
		for _, size := range []int{0, 0x4000, 0xc000, limit * 2} {
			_, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
				Mapper: id,
				PRG:    make([]byte, size),
			})
			assert.Error(t, err)
		}
		for size := 0x8000; size <= limit; size *= 2 {
			mem := latchMapper(t, id, size)
			state, handled := mem.Write(mem.PowerOn(), 0xa000, 0xff)
			assert.True(t, handled)
			assert.Equal(t, size-len(mem.banks[0].prg), mem.Mapping(state)[4])
		}
	}
}

func latchMapper(t *testing.T, id uint16, size int) *Mapper {
	t.Helper()
	mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
		Mapper: id,
		PRG:    make([]byte, size),
	})
	assert.NoError(t, err)
	return mem
}
