package m6502

import "github.com/retroenv/retrogolib/arch/cpu/cpu6502"

// branchPath identifies a pointer selection or an interrupt seed.
// Zero is an unsplit path.
// The low bit identifies a selected pointer instead of the default pointer.
type branchPath uint32

const (
	loopIndexLimit = 16
	// Each index byte and one unknown index need two paths.
	loopPathSpan = 2 * (256 + 1)
	// Unmapped origins share the two generic loop paths.
	unknownLoopPath branchPath = 2
)

type loopOrigin struct {
	context     int
	physical    int
	pc          uint16
	speculative bool
}

// loopPaths admits a bounded set of known indices for one loop origin.
// Other indices use a shared path and the normal register merge.
type loopPaths struct {
	base    branchPath
	indices [4]uint64
	count   uint8
}

func (ex *mappingExplorer) loopBranchPath(loc, next flowLocation, regs registers, branch flowInstruction) branchPath {
	physical, mapped := ex.views.Mapping(loc.state).Physical(loc.pc)
	if !mapped {
		return unknownLoopPath
	}
	origin := loopOrigin{
		context:     loc.context,
		physical:    physical,
		pc:          loc.pc,
		speculative: loc.speculative,
	}
	paths := ex.loopPaths[origin]
	if paths == nil {
		base := ex.nextLoopPath + loopPathSpan
		if base < ex.nextLoopPath || base > ^branchPath(0)-(loopPathSpan-1) {
			return unknownLoopPath
		}
		if ex.loopPaths == nil {
			ex.loopPaths = make(map[loopOrigin]*loopPaths)
		}

		ex.nextLoopPath = base
		paths = &loopPaths{
			base: base,
		}
		ex.loopPaths[origin] = paths
	}

	target := next.pc + uint16(int16(int8(branch.operand)))
	index := ex.loopPointerIndex(loc, target, regs)

	return paths.base + branchPath(paths.indexKey(index))*2
}

func (ex *mappingExplorer) loopPointerIndex(loc flowLocation, target uint16, regs registers) knownByte {
	load, ok := readFlowInstruction(ex.mem, loc.state, target)
	if !ok {
		return knownByte{}
	}
	switch load.op.Addressing {
	case cpu6502.AbsoluteXAddressing, cpu6502.IndirectXAddressing:
		return regs.x
	case cpu6502.AbsoluteYAddressing, cpu6502.IndirectYAddressing:
		return regs.y
	default:
		return knownByte{}
	}
}

func (paths *loopPaths) indexKey(index knownByte) uint16 {
	if !index.known() {
		return 0
	}
	word := index.value / 64
	bit := uint64(1) << (index.value % 64)
	if paths.indices[word]&bit == 0 {
		if paths.count == loopIndexLimit {
			return 0
		}
		paths.indices[word] |= bit
		paths.count++
	}

	return uint16(index.value) + 1
}

// retireLoopPaths releases index sets of obsolete analyses. Path IDs are not
// reused, because a caller can still hold an old path ID.
func (ex *mappingExplorer) retireLoopPaths() {
	for origin := range ex.loopPaths {
		if !ex.currentInputs(origin.context) {
			delete(ex.loopPaths, origin)
		}
	}

	for cursor := range ex.loopCursorPaths {
		if !ex.currentInputs(cursor.origin.context) {
			delete(ex.loopCursorPaths, cursor)
		}
	}

	for path, context := range ex.localLoopPaths {
		if !ex.currentInputs(context) {
			delete(ex.localLoopPaths, path)
		}
	}
}
