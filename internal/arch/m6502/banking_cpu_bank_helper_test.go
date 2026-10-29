package m6502

import (
	"fmt"
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

const (
	cpuBankHelperBanks   = 16
	cpuBankHelperSize    = 0x8000
	cpuBankHelperWindow  = 0x8000
	cpuBankHelperPC      = 0xe100
	cpuBankHelperReturn  = 0xe300
	cpuBankHelperShadow  = 0x30
	cpuBankHelperControl = 0x5000
)

var cpuBankHelperOperations = []struct {
	name   string
	opcode byte
	mask   byte
	upper  byte
}{
	{
		name:   "or",
		opcode: 0x09,
		mask:   0x70,
	},
	{
		name:   "and",
		opcode: 0x29,
		mask:   0x0f,
		upper:  0xf0,
	},
	{
		name:   "xor",
		opcode: 0x49,
		mask:   0x70,
	},
}

// A short bank helper must retain each selector and its returned shadow bytes.
func TestCPUBankHelperKeepsSelectors(t *testing.T) {
	for _, speculative := range []bool{false, true} {
		for _, transfer := range []byte{0, 0x8a, 0x98} {
			for _, operation := range cpuBankHelperOperations {
				t.Run(fmt.Sprintf("%v/%02X/%s", speculative, transfer, operation.name), func(t *testing.T) {
					cart := cpuBankHelperCart(transfer, operation.opcode, operation.mask)
					mem, err := mapper.New(&Arch6502{}, cart)
					assert.NoError(t, err)
					ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
					for bank := range cpuBankHelperBanks {
						input := byte(bank) | operation.upper
						want := input | operation.mask
						switch operation.opcode {
						case 0x29:
							want = input & operation.mask
						case 0x49:
							want = input ^ operation.mask
						}

						t.Run(fmt.Sprintf("bank-%d", bank), func(t *testing.T) {
							checkCPUBankHelper(t, ex, transfer, input, want, bank, speculative)
						})
					}
				})
			}
		}
	}
}

func TestCPUBankHelperKeepsUnknownSelector(t *testing.T) {
	for _, operation := range cpuBankHelperOperations {
		t.Run(operation.name, func(t *testing.T) {
			cart := cpuBankHelperCart(0x98, operation.opcode, operation.mask)
			mem, err := mapper.New(&Arch6502{}, cart)
			assert.NoError(t, err)
			ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
			state, handled := mem.Write(mem.PowerOn(), cpuBankHelperControl, 0)
			assert.True(t, handled)
			ex.callFrom(cpuBankHelperPC, returnSite{
				context: rootContext,
				pc:      cpuBankHelperReturn,
				state:   state,
			})
			assert.NoError(t, ex.explore(t.Context()))
			assert.False(t, ex.limited)
			found := false
			for loc, returned := range ex.seen {
				if loc.context != rootContext || loc.pc != cpuBankHelperReturn {
					continue
				}
				found = true
				_, known := mem.ReadSnapshot(loc.state.WithoutGuesses(), cpuBankHelperWindow)
				assert.False(t, known)
				assert.False(t, returned.ram.read(cpuBankHelperShadow).known())
				assert.False(t, returned.ram.read(cpuBankHelperShadow+1).known())
			}

			assert.True(t, found)
		})
	}
}

func cpuBankHelperCart(transfer, operation, mask byte) *cartridge.Cartridge {
	code := make([]byte, 0, 11)
	if transfer != 0 {
		code = append(code, transfer)
	}
	code = append(code, 0x85, cpuBankHelperShadow, operation, mask,
		0x8d, 0, 0x50, 0x85, cpuBankHelperShadow+1, 0x60,
	)
	cart := &cartridge.Cartridge{
		Mapper: 111,
		PRG:    make([]byte, cpuBankHelperBanks*cpuBankHelperSize),
	}
	for bank := range cpuBankHelperBanks {
		base := bank * cpuBankHelperSize
		copy(cart.PRG[base+cpuBankHelperPC-cpuBankHelperWindow:], code)
		for selector := range cpuBankHelperBanks {
			cart.PRG[base+cpuBankHelperReturn-cpuBankHelperWindow+2*selector] = 0x60
		}
	}

	return cart
}

func checkCPUBankHelper(t *testing.T, ex *mappingExplorer, transfer, input, want byte, bank int, speculative bool) {
	t.Helper()

	regs := registers{
		a: fullyKnown(0xa5),
		x: fullyKnown(0x5a),
		y: fullyKnown(0xc3),
	}
	switch transfer {
	case 0:
		regs.a = fullyKnown(input)
	case 0x8a:
		regs.x = fullyKnown(input)
	case 0x98:
		regs.y = fullyKnown(input)
	}
	returnPC := uint16(cpuBankHelperReturn + 2*bank)
	state, handled := ex.mem.Write(ex.mem.PowerOn(), cpuBankHelperControl, 0)
	assert.True(t, handled)
	ex.callFrom(cpuBankHelperPC, returnSite{
		context:     rootContext,
		pc:          returnPC,
		state:       state,
		registers:   regs,
		speculative: speculative,
	})
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, ex.limited)
	found := false
	for loc, returned := range ex.seen {
		if loc.context != rootContext || loc.pc != returnPC {
			continue
		}
		found = true
		_, known := ex.mem.ReadSnapshot(loc.state.WithoutGuesses(), cpuBankHelperWindow)
		assert.True(t, known)
		physical, mapped := ex.views.Mapping(loc.state).Physical(cpuBankHelperWindow)
		assert.True(t, mapped)
		assert.Equal(t, bank*cpuBankHelperSize, physical)
		assert.Equal(t, fullyKnown(input), returned.ram.read(cpuBankHelperShadow))
		assert.Equal(t, fullyKnown(want), returned.ram.read(cpuBankHelperShadow+1))
	}

	assert.True(t, found)
}
