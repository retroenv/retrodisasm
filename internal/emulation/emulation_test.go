package emulation

import (
	"slices"
	"testing"
	"time"

	"github.com/retroenv/nesgoemu/pkg/controller"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

type operandMapper map[uint16]int

func (m operandMapper) PRGROMOffset(address uint16) (int, bool) {
	physical, ok := m[address]
	return physical, ok
}

func TestRunRecordsStarts(t *testing.T) {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x8000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, []byte{
		0xa9, 0x00, // $8000: lda #0
		0x85, 0x00, // $8002: sta $00
		0x4c, 0x07, 0x80, // $8004: jmp $8007
		0xe8,             // $8007: inx
		0x4c, 0x07, 0x80, // $8008: jmp $8007
	})
	copy(cart.PRG[0x7ffa:], []byte{0x07, 0x80, 0x00, 0x80, 0x07, 0x80})
	prg := slices.Clone(cart.PRG)

	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, prg, cart.PRG)

	starts := make([]uint16, 0, len(result.Starts))
	for _, start := range result.Starts {
		assert.Equal(t, 0, start.Mapping[4])
		starts = append(starts, start.Address)
	}
	// The reset address and the jump target are starts. The instructions
	// that follow other instructions are not, also after a store that does
	// not change the mapping.
	assert.Equal(t, []uint16{0x8000, 0x8007}, starts)
	assert.Equal(t, []int{0, 2, 4, 7, 8}, result.Code)
	assert.Equal(t, []int{1, 3, 5, 6, 9, 10}, result.Operands)
}

func TestRunRecordsGxROMBankChange(t *testing.T) {
	cart := cartridge.New()
	cart.Mapper = 66
	cart.PRG = make([]byte, 0x10000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, []byte{0xa9, 0x10, 0x8d, 0xf0, 0xff})
	copy(cart.PRG[0x8005:], []byte{0x4c, 0, 0x81})
	copy(cart.PRG[0x8100:], []byte{0xe8, 0x4c, 0, 0x81})
	for _, base := range []int{0, 0x8000} {
		// The ROM value permits the write on boards with bus conflicts.
		cart.PRG[base+0x7ff0] = 0xff
		copy(cart.PRG[base+0x7ffa:], []byte{0, 0x81, 0, 0x80, 0, 0x81})
	}
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, []int{0, 2, 0x8005, 0x8100, 0x8101}, result.Code)
	found := false
	for _, start := range result.Starts {
		if start.Address == 0x8005 && start.Mapping[4] == 0x8000 {
			found = true
		}
	}
	assert.True(t, found)
}

func TestRunRecordsBNROMBankChange(t *testing.T) {
	cart := cartridge.New()
	cart.Mapper = 34
	cart.PRG = make([]byte, 0x10000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, []byte{0xa9, 0x01, 0x8d, 0xf0, 0xff})
	copy(cart.PRG[0x8005:], []byte{0x4c, 0, 0x81})
	copy(cart.PRG[0x8100:], []byte{0xe8, 0x4c, 0, 0x81})
	for _, base := range []int{0, 0x8000} {
		// The ROM value permits the write on boards with bus conflicts.
		cart.PRG[base+0x7ff0] = 0xff
		copy(cart.PRG[base+0x7ffa:], []byte{0, 0x81, 0, 0x80, 0, 0x81})
	}
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, []int{0, 2, 0x8005, 0x8100, 0x8101}, result.Code)
}

func TestRunRecordsOperandsAcrossBankWindows(t *testing.T) {
	cart := cartridge.New()
	cart.Mapper = 2
	cart.PRG = make([]byte, 0x10000)
	cart.CHR = make([]byte, 0x2000)
	// The opcode is in bank 0. Its operands are in the fixed bank 3.
	cart.PRG[0x3fff] = 0x4c
	copy(cart.PRG[0xc000:], []byte{0, 0xc1})
	copy(cart.PRG[0xc100:], []byte{0x4c, 0, 0xc1})
	copy(cart.PRG[0xfffa:], []byte{0, 0xc1, 0xff, 0xbf, 0, 0xc1})
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, []int{0x3fff, 0xc100}, result.Code)
	assert.Equal(t, []int{0xc000, 0xc001, 0xc101, 0xc102}, result.Operands)
}

func TestRecordOperandsRejectsInvalidMappings(t *testing.T) {
	for _, physical := range []int{-1, 0x8000} {
		rec := recorder{
			prg: operandMapper{
				0xa000: physical,
				0xa001: 0x6001,
			},
			rom:          make([]byte, 0x8000),
			operands:     set.New[int](),
			operandViews: set.New[mapper.InstructionLocation](),
		}
		rec.recordOperands(0x9fff, 0x1fff, 3)
		assert.Equal(t, []int{0x6001}, set.Sorted(rec.operands))
	}
	rec := recorder{
		prg: operandMapper{
			0xa001: 0x6001,
			0x0000: 0x1000,
			0x0001: 0x1001,
		},
		rom:          make([]byte, 0x8000),
		operands:     set.New[int](),
		operandViews: set.New[mapper.InstructionLocation](),
	}
	rec.recordOperands(0x9ffe, 0x1ffe, 3)
	assert.Equal(t, []int{0x1fff}, set.Sorted(rec.operands))
	rec.recordOperands(0xffff, 0x7fff, 3)
	assert.Equal(t, []int{0x1fff}, set.Sorted(rec.operands))
}

func TestRunRecordsUNROM512BankChange(t *testing.T) {
	for _, battery := range []byte{0, 1} {
		cart := cartridge.New()
		cart.Mapper = 30
		cart.Battery = battery
		cart.PRG = make([]byte, 0x10000)
		cart.CHR = nil
		code := []byte{0xa9, 0xe2, 0x8d, 0, 0xc8}
		if battery != 0 {
			code = append(code, 0xa9, 0xaa, 0x8d, 0x55, 0x95)
		}
		code = append(code, 0x20, 0, 0x80)
		loop := uint16(0xc000 + len(code))
		code = append(code, 0x4c, byte(loop), byte(loop>>8))
		copy(cart.PRG[0xc000:], code)
		cart.PRG[0xc800] = 0xff
		copy(cart.PRG[0x8000:], []byte{0xa9, 0x42, 0x60})
		copy(cart.PRG[0xfffa:], []byte{byte(loop), byte(loop >> 8), 0, 0xc0, byte(loop), byte(loop >> 8)})
		result, err := Run(t.Context(), cart, Options{
			Frames:  2,
			Timeout: time.Minute,
		})
		assert.NoError(t, err)
		assert.True(t, slices.Contains(result.Code, 0x8000))
		assert.True(t, slices.Contains(result.Code, 0x8002))
		assert.False(t, slices.Contains(result.Code, 0))
		assert.False(t, slices.Contains(result.Code, 0x4000))
	}
}

func TestInputScriptsAreValid(t *testing.T) {
	// The emulator accepts only events in increasing frame order before the
	// last frame. The menu and random scripts press Start only in the menus.
	for i, script := range inputScripts {
		for _, frames := range []uint64{2, 64, 3600} {
			events := script(frames)
			for j, event := range events {
				assert.True(t, event.Frame < frames, i, frames)
				if j > 0 {
					assert.True(t, events[j-1].Frame < event.Frame, i, frames)
				}
				if i > 0 && event.Buttons&controller.Start != 0 {
					assert.True(t, event.Frame < menuFrames, i)
				}
			}
		}
		assert.Equal(t, script(3600), script(3600))
	}
}

func TestMergeResults(t *testing.T) {
	var low, high mapper.Mapping
	low[4] = 0
	high[4] = 0x2000
	result := mergeResults([]Result{
		{
			Starts:   []Location{{Mapping: high, Address: 0x8000}},
			Code:     []int{2, 4},
			Views:    []mapper.InstructionLocation{{ROMOffset: 2, Address: 0xa002}, {ROMOffset: 4, Address: 0x8004}},
			Operands: []int{1, 3},
			Frames:   10,
		},
		{
			Starts:   []Location{{Mapping: low, Address: 0x8000}, {Mapping: high, Address: 0x8000}},
			Code:     []int{0, 2},
			Views:    []mapper.InstructionLocation{{ROMOffset: 2, Address: 0x8002}, {ROMOffset: 2, Address: 0xa002}},
			Operands: []int{4, 5},
			Frames:   12,
		},
	})
	assert.Equal(t, []Location{{Mapping: low, Address: 0x8000}, {Mapping: high, Address: 0x8000}}, result.Starts)
	assert.Equal(t, []int{0, 2, 4}, result.Code)
	// The first run executes offset 4 as an opcode.
	assert.Equal(t, []int{1, 3, 5}, result.Operands)
	assert.Equal(t, uint64(12), result.Frames)
	assert.Equal(t, []mapper.InstructionLocation{
		{ROMOffset: 2, Address: 0x8002},
		{ROMOffset: 2, Address: 0xa002},
		{ROMOffset: 4, Address: 0x8004},
	}, result.Views)
}

func TestRunRecordsCPUAddressAliases(t *testing.T) {
	cart := cartridge.New()
	cart.PRG = make([]byte, 0x4000)
	cart.CHR = make([]byte, 0x2000)
	copy(cart.PRG, []byte{0xa9, 1, 0x4c, 0, 0xc0})
	copy(cart.PRG[0x3ffa:], []byte{0, 0xc0, 0, 0x80, 0, 0xc0})
	result, err := Run(t.Context(), cart, Options{
		Frames:  2,
		Timeout: time.Minute,
	})
	assert.NoError(t, err)
	assert.Equal(t, []int{0, 2}, result.Code)
	assert.Equal(t, []mapper.InstructionLocation{
		{ROMOffset: 0, Address: 0x8000},
		{ROMOffset: 0, Address: 0xc000},
		{ROMOffset: 2, Address: 0x8002},
		{ROMOffset: 2, Address: 0xc002},
	}, result.Views)
}
