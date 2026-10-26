package mapper

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestViewWritesSelectOtherBanks(t *testing.T) {
	for _, test := range []struct {
		name    string
		mapper  uint16
		address uint16
		initial uint16
		value   byte
		target  uint16
		changed bool
	}{
		{name: "Camerica bank", mapper: 71, address: 0xc000, value: 3, target: 0x80e7, changed: true},
		{name: "same bank", mapper: 71, address: 0xc000, target: 0x80e7},
		{name: "fixed target", mapper: 71, address: 0xc000, value: 3, target: 0xcfe8},
		{name: "MMC2 bank", mapper: 9, address: 0xa000, value: 3, target: 0x8007, changed: true},
		{name: "ordinary RAM", mapper: 9, address: 0x6000, initial: 0xa000, value: 3, target: 0x8007},
		{name: "bus conflicts", mapper: 2, address: 0x8000, value: 3, target: 0x8007},
	} {
		t.Run(test.name, func(t *testing.T) {
			mem, err := New(&mockArchitecture{bankWindowSize: 0x2000}, &cartridge.Cartridge{
				Mapper: test.mapper,
				PRG:    make([]byte, 0x20000),
			})
			assert.NoError(t, err)
			initial := test.initial
			if initial == 0 {
				initial = test.address
			}
			state, handled := mem.Write(mem.PowerOn(), initial, 0)
			assert.True(t, handled)
			view := mem.NewView(state, mem.Mapping(state))
			before := view.Snapshot()
			assert.Equal(t, test.changed, view.WriteSelectsOtherBank(test.address, test.value, test.target))
			assert.Equal(t, before, view.Snapshot())
		})
	}
}
