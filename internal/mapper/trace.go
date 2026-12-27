package mapper

import (
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/codedatalog"
)

// MappingWindowSize is the number of bytes in one CPU window.
const MappingWindowSize = 0x2000

// Mapping identifies the physical bytes visible in the eight 8 KiB CPU windows.
// Unmapped windows contain -1. Register latches are deliberately excluded so
// traces with identical address translation can share decoded instructions.
type Mapping [8]int

// Exploration contains discovered mappings and reports bounded analysis.
// Limited exploration retains static fallthrough to avoid dropping continuations.
type Exploration struct {
	Traces  []Trace
	Limited bool
}

// ExplorationHints supplies CPU annotations and physical CDL flags to exploration.
type ExplorationHints struct {
	CodeHint    func(Mapping, uint16) program.OffsetType
	CodeDataLog []codedatalog.PrgFlag
}

// Trace describes entry points discovered for one CPU mapping. Stops prevent
// static fallthrough past register writes; their successors have their own entries.
type Trace struct {
	State   Snapshot
	Entries []uint16
	Stops   []uint16
}

// Mapping returns the address-translation identity independently of register latches.
func (m *Mapper) Mapping(state Snapshot) Mapping {
	var key Mapping
	for i := range key {
		key[i] = -1
	}

	if m.layout == nil {
		return key
	}
	for _, win := range m.layout.Windows(state) {
		for i := 0; i < win.size; i += MappingWindowSize {
			key[(int(win.address)+i)/MappingWindowSize] = win.romOffset + i
		}
	}

	return key
}

// PhysicalOffset returns the ROM offset at address, or -1 for an unmapped window.
func (key Mapping) PhysicalOffset(address uint16) int {
	base := key[address/MappingWindowSize]
	if base < 0 {
		return -1
	}
	return base + int(address%MappingWindowSize)
}

// MappingBank returns the physical PRG bank that the mapping selects at the
// address, or -1 if the address maps no bank.
func (m *Mapper) MappingBank(mapping Mapping, address uint16) int {
	offset := mapping.PhysicalOffset(address)
	if m.layout == nil || offset < 0 {
		return -1
	}
	return offset / m.layout.BankSize()
}

// PRGBankSize returns the size of a physical PRG bank, or zero without banks.
func (m *Mapper) PRGBankSize() int {
	if m.layout == nil {
		return 0
	}
	return m.layout.BankSize()
}

// PRGBank returns the physical PRG bank that the selected state maps at the
// address, or -1 if the address maps no bank.
func (m *Mapper) PRGBank(address uint16) int {
	offset, ok := m.Resolve(address)
	if m.layout == nil || !ok {
		return -1
	}
	return offset / m.layout.BankSize()
}
