package mapper

import (
	"cmp"

	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/codedatalog"
)

// mappingWindowSize is the size of the CPU window of each Mapping entry.
const mappingWindowSize = 0x2000

// Mapping identifies the physical bytes visible in the eight 8 KiB CPU windows.
// Unmapped windows contain -1. Register latches are deliberately excluded so
// traces with identical address translation can share decoded instructions.
type Mapping [8]int

// Exploration contains the code that the exploration found, grouped by bank
// view, and reports bounded analysis.
// Limited exploration has no stops, because some successors are not explored.
type Exploration struct {
	Views   []View
	Stops   []Stop
	Limited bool
}

// ExplorationHints supplies CPU annotations and physical CDL flags to exploration.
// Entries are code addresses that the static analysis found and the
// exploration did not reach, for example through jump tables.
type ExplorationHints struct {
	CodeHint    func(uint16) program.OffsetType
	CodeDataLog []codedatalog.PrgFlag
	Entries     []Entry
	// Emulated are the code starts that an emulator executed. The analysis of
	// a view follows them after the code that it reaches from the entries.
	Emulated []Entry
}

// Entry is a code address in one mapper state.
type Entry struct {
	State       Snapshot
	Address     uint16
	Speculative bool

	// Vector is the CPU address of the interrupt vector for a confirmed RAM JMP.
	// Zero identifies an ordinary code entry.
	Vector uint16
	// InterruptPrefix contains the verified RAM instructions before the JMP.
	InterruptPrefix string
}

// RAMInterruptProgram identifies a RAM entry and its instructions before an absolute JMP.
type RAMInterruptProgram struct {
	Entry  uint16
	Prefix string
}

// RAMInterruptOrigin keeps the interrupt vector and the RAM prefix of an assignment.
type RAMInterruptOrigin struct {
	Vector uint16
	Prefix string
}

// RAMPointer identifies two pointer bytes by their physical RAM offsets.
type RAMPointer struct {
	Low, High uint16
}

// RAMCallback is a code address that a program stores in a RAM pointer.
// From is the address of the store instruction.
type RAMCallback struct {
	Pointer RAMPointer
	Target  uint16
	From    uint16
}

// RAMCallbacks holds the RAM callback results of the analysis of one bank
// view.
type RAMCallbacks struct {
	// Uses holds the pointers of indirect jumps that the code before the
	// jump does not write. Pointers of indirect data accesses are excluded.
	Uses []RAMPointer
	// Stores holds the literal words that explored code stores in pointers.
	// Pointers of indirect data accesses are excluded.
	Stores []RAMCallback
	// Connected holds the targets that the view connects with its own
	// stores and jumps.
	Connected []uint16
}

// Stop is a mapper register write or a call that returns into another bank.
// The static analysis must not continue after it if it changes a window
// that the analysis maps. Windows has bit n set for the 8 KiB CPU window at
// n*$2000.
type Stop struct {
	Physical int
	Address  uint16
	Windows  uint8
	// Inline marks a call that consumed its return address. Later rounds
	// keep this boundary when they retain the caller's code.
	Inline bool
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
		for i := 0; i < win.size; i += mappingWindowSize {
			key[(int(win.address)+i)/mappingWindowSize] = win.romOffset + i
		}
	}

	return key
}

// Physical returns the ROM offset that the mapping shows at the address.
func (key Mapping) Physical(address uint16) (int, bool) {
	base := key[address/mappingWindowSize]
	if base < 0 {
		return 0, false
	}
	return base + int(address%mappingWindowSize), true
}

// Mapped returns the CPU windows that the mapping maps, with bit n set for
// the window at n*$2000.
func (key Mapping) Mapped() uint8 {
	var windows uint8
	for i, base := range key {
		if base >= 0 {
			windows |= 1 << i
		}
	}

	return windows
}

// Changed returns the CPU windows that map different bytes in the two mappings.
func (key Mapping) Changed(other Mapping) uint8 {
	var windows uint8
	for i := range key {
		if key[i] != other[i] {
			windows |= 1 << i
		}
	}

	return windows
}

// CompareRAMInterruptPrograms orders programs by entry and prefix bytes.
func CompareRAMInterruptPrograms(a, b RAMInterruptProgram) int {
	return cmp.Or(cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Prefix, b.Prefix))
}

// CompareRAMInterruptOrigins orders origins by vector and prefix bytes.
func CompareRAMInterruptOrigins(a, b RAMInterruptOrigin) int {
	return cmp.Or(cmp.Compare(a.Vector, b.Vector), cmp.Compare(a.Prefix, b.Prefix))
}
