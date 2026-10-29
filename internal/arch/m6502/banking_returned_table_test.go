package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

const (
	returnedTableBanks        = 6
	returnedTableBase         = 0xe400
	returnedTableHandler      = 0xe300
	returnedTableStride       = 0x20
	returnedTableMarker       = 0x40
	returnedTableContinuation = 0xe006
	returnedTableNINARegister = 0x7ffd
)

func TestReturnedWordTableFindsIndependentCallbacks(t *testing.T) {
	for _, pointer := range []uint16{0x20, 0x420, 0x820} {
		for _, highFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%04X/%v", pointer, highFirst), func(t *testing.T) {
				cart := returnedWordTableCart(pointer, highFirst)
				_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
				assert.False(t, ex.limited)
				for bank := range returnedTableBanks {
					assert.True(t, returnedTableBankReached(ex, bank), "bank %d", bank)
				}

				found := false
				for loc, regs := range ex.seen {
					if loc.context == rootContext && loc.pc == returnedTableContinuation {
						found = true
						assert.Equal(t, fullyKnown(0), regs.ram.read(returnedTableMarker))
						physical, mapped := ex.views.Mapping(loc.state).Physical(0x8000)
						assert.True(t, mapped)
						assert.Equal(t, 0, physical)
					}
				}

				assert.True(t, found)
			})
		}
	}
}

func TestReturnedWordTableRequiresMatchingJump(t *testing.T) {
	for _, overwritten := range []bool{false, true} {
		cart := returnedWordTableCart(0x20, false)
		if overwritten {
			copy(cart.PRG[returnedTableHandler:], []byte{0x60})
			copy(cart.PRG[0xe003:], []byte{
				0xa9, 0xe0, 0x85, 0x20, 0xa9, 0xe3, 0x85, 0x21,
				0x20, 0, 0xe2, 0x40,
			})
			cart.PRG[0xe3e0] = 0x60
		} else {
			cart.PRG[0xe003] = 0x40
		}
		_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
		for bank := 1; bank < returnedTableBanks; bank++ {
			assert.False(t, returnedTableBankReached(ex, bank))
		}
	}
}

func TestReturnedWordTableRejectsRAMSource(t *testing.T) {
	cart := returnedWordTableCart(0x20, false)
	cart.PRG[0xe105] = 4
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x8d, 0, 4, 0xa9, 0xe3, 0x8d, 1, 4,
		0x20, 0, 0xe1, 0x20, 0, 0xe2, 0x40,
	})
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, returnedTableBankReached(ex, 0))
	for bank := 1; bank < returnedTableBanks; bank++ {
		assert.False(t, returnedTableBankReached(ex, bank))
	}
}

func TestReturnedWordTableStopsAtInvalidEntry(t *testing.T) {
	cart := returnedWordTableCart(0x20, false)
	cart.PRG[returnedTableBase+2] = 0
	cart.PRG[returnedTableBase+3] = 0
	_, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, returnedTableBankReached(ex, 0))
	for bank := 1; bank < returnedTableBanks; bank++ {
		assert.False(t, returnedTableBankReached(ex, bank))
	}
}

func TestReturnedWordTableRejectsMapperRegister(t *testing.T) {
	cart := returnedWordTableCart(returnedTableNINARegister, false)
	cart.Mapper = 34
	cart.CHR = make([]byte, 0x10000)
	copy(cart.PRG[:0x8000], cart.PRG[0x8000:])
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	assert.True(t, mem.IsRegister(returnedTableNINARegister))
	state, handled := mem.Write(mem.PowerOn(), returnedTableNINARegister, 0)
	assert.True(t, handled)
	_, access := mem.RAM(state, returnedTableNINARegister)
	assert.Equal(t, mapper.RAMRead|mapper.RAMWrite, access)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	ex.seedEntries([]mapper.Entry{
		{
			State:   state,
			Address: 0xe000,
		},
	})
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, ex.limited)
	for bank := 1; bank < returnedTableBanks; bank++ {
		target := uint16(returnedTableHandler + bank*returnedTableStride)
		for loc := range ex.seen {
			assert.NotEqual(t, target, loc.pc)
		}
	}
}

func returnedWordTableCart(pointer uint16, highFirst bool) *cartridge.Cartridge {
	cart := counterLoopCartridge([]byte{0x60})
	copy(cart.PRG[0xe000:], []byte{0x20, 0, 0xe1, 0x20, 0, 0xe2, 0x40})
	first := pointer
	second := pointer + 1
	index := byte(0)
	step := byte(0xc8)
	if highFirst {
		first, second = second, first
		index = 1
		step = 0x88
	}

	code := []byte{0xa9, 0, 0x85, 0x10, 0xa9, 0xe4, 0x85, 0x11, 0xa0, index, 0xb1, 0x10}
	code = appendRecordRAM(code, 0x8d, first)
	code = append(code, step, 0xb1, 0x10)
	code = appendRecordRAM(code, 0x8d, second)
	copy(cart.PRG[0xe100:], append(code, 0x60))
	copy(cart.PRG[0xe200:], []byte{0x6c, byte(pointer), byte(pointer >> 8)})
	for bank := range returnedTableBanks {
		cart.PRG[bank*0x2000] = 0x60
		target := uint16(returnedTableHandler + bank*returnedTableStride)
		copy(cart.PRG[returnedTableBase+2*bank:], []byte{byte(target), byte(target >> 8)})
		copy(cart.PRG[target:], []byte{
			0xa9, byte(bank), 0x85, returnedTableMarker,
			0x8d, 0, 0xa0, 0x20, 0, 0x80, 0x60,
		})
	}

	return cart
}

func returnedTableBankReached(ex *mappingExplorer, bank int) bool {
	for loc := range ex.seen {
		if loc.pc == 0x8000 {
			physical, mapped := ex.views.Mapping(loc.state).Physical(loc.pc)
			if mapped && physical == bank*0x2000 {
				return true
			}
		}
	}

	return false
}
