package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMConstantsKeepFullZeroPage(t *testing.T) {
	var ram ramConstants
	for address := range 256 {
		ram.write(uint16(address), fullyKnown(byte(address)))
	}
	for address := range 256 {
		assert.Equal(t, fullyKnown(byte(address)), ram.read(uint16(address)))
	}
	copyRAM := ram
	copyRAM.write(0xff, knownByte{})
	assert.Equal(t, fullyKnown(0xff), ram.read(0xff))
	assert.Equal(t, knownByte{}, copyRAM.read(0xff))
	assert.Equal(t, fullyKnown(0), copyRAM.read(0))
	assert.Equal(t, copyRAM, ram.join(copyRAM))
}

func TestRAMValuesHaveCanonicalIdentity(t *testing.T) {
	var first, second ramConstants
	for address := range 256 {
		first.write(uint16(address), fullyKnown(byte(address)))
		second.write(uint16(255-address), fullyKnown(byte(255-address)))
	}
	assert.Equal(t, first, second)
	count := 0
	for address, value := range first.values.entries() {
		assert.Equal(t, fullyKnown(byte(address)), value)
		count++
	}
	assert.Equal(t, 256, count)
	for address := range 256 {
		first.write(uint16(address), knownByte{})
	}
	assert.Equal(t, ramValues{}, first.values)
}

func TestRAMValuesSelectOnlyRequestedInputs(t *testing.T) {
	var ram ramConstants
	for address := range 256 {
		ram.write(uint16(address), fullyKnown(byte(address)))
	}
	inputs := ramInputs{zero: [4]uint64{0, ^uint64(0), 1, 1 << 63}}
	selected := ram.values.selectInputs(inputs)
	for address := range 256 {
		want := knownByte{}
		if inputs.zero[address/64]&(uint64(1)<<(address%64)) != 0 {
			want = fullyKnown(byte(address))
		}
		assert.Equal(t, want, selected.read(uint16(address)))
	}
	assert.Equal(t, ram.values.block(1), selected.block(1))
}

func TestRAMCallEffectsCoverFullZeroPage(t *testing.T) {
	var caller, exit ramConstants
	for address := range 256 {
		caller.write(uint16(address), fullyKnown(byte(address)))
		switch address % 3 {
		case 0:
			exit.write(uint16(address), fullyKnown(byte(address+1)))
		case 1:
			exit.write(uint16(address), knownByte{})
		}
	}
	returned := caller.afterCall(exit)
	for address := range 256 {
		want := fullyKnown(byte(address))
		switch address % 3 {
		case 0:
			want = fullyKnown(byte(address + 1))
		case 1:
			want = knownByte{}
		}
		assert.Equal(t, want, returned.read(uint16(address)))
	}
}

func TestExplorePointerSurvivesOtherRAMStores(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	code := make([]byte, 0, 43)
	code = append(code, 0xa9, 0x80, 0x85, 0, 0xa9, 0xe1, 0x85, 1)
	for address := range byte(16) {
		code = append(code, 0x85, 0x10+address)
	}
	code = append(code, 0x6c, 0, 0)
	copy(cart.PRG[0xe000:], code)
	copy(cart.PRG[0xe180:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, lowerBank(0x4000), 0x8000))
}

func TestQueuedPointerKeepsTargetAfterJoin(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x6c, 0x10, 0})
	cart.PRG[0xe100] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	loc := flowLocation{
		context: rootContext,
		state:   mem.PowerOn(),
		pc:      0xe000,
	}
	var regs registers
	regs.ram.write(0x10, fullyKnown(0))
	regs.ram.write(0x11, fullyKnown(0xe1))
	ex.enqueue(loc, regs)
	ex.enqueue(loc, registers{})
	assert.NoError(t, ex.explore(t.Context()))
	target := callEntry{
		state: loc.state,
		pc:    0xe100,
	}
	assert.True(t, ex.marks[target] != 0)
}
