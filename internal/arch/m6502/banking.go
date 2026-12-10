package m6502

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"maps"
	"slices"
	"unique"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/codedatalog"
	"github.com/retroenv/retrogolib/set"
)

const (
	// rootContext is the call context of code that has no caller to return to.
	rootContext = -1

	// mappingLocationLimit bounds the memory of the exploration. The analysis
	// of each function only depends on the registers that it uses, so that
	// real programs stay far below the limit.
	mappingLocationLimit = 1 << 20

	// widenLimit is the number of mapper states of one location in one call
	// context before the exploration joins the states of the location. A low
	// limit keeps large programs below mappingLocationLimit. Measurements with
	// emulated code show that a higher limit finds no more code.
	widenLimit = 2

	// plausibleInstructions bounds each code probe. Pointer tables can decode
	// as more than 16 valid instructions before an invalid opcode appears.
	plausibleInstructions = 64

	prgStartAddress = 0x8000
	windowSize      = 0x2000

	// prgWindows are the CPU windows of the cartridge ROM, $8000 to $FFFF.
	prgWindows = 0xf0
)

// interruptVectors are the vectors of the handlers that can start in any state
// of the program. The reset handler starts in the power-on state.
var interruptVectors = []uint16{
	cpu6502.NMIAddress,
	cpu6502.IrqAddress,
}

// flowLocation is a program counter in one mapper state and call context.
type flowLocation struct {
	context     int
	state       mapper.Snapshot
	pc          uint16
	path        branchPath
	branch      bool
	speculative bool
}

type flowWork struct {
	location  flowLocation
	registers registers
}

// callEntry identifies code in one mapper state and records its path origin.
type callEntry struct {
	state       mapper.Snapshot
	pc          uint16
	speculative bool
}

// codeProbe stores both successful and failed code checks.
type codeProbe bool

// callKey identifies one analysis of a function. Callers with equal entry
// registers share the analysis and receive all of its exits. Inline operand
// readers also need the caller's return address. A jump from a function that
// saved the stack pointer has a separate analysis, because a wait loop after
// the jump can return to the callers of that function.
type callKey struct {
	inputs     dependency
	entry      callEntry
	registers  registers
	returnPC   uint16
	savesStack bool
}

// returnSite is the instruction after a call, in the call context of the
// caller. It holds the mapper state and registers of the caller at the call,
// which replace the inherited values of the function exits.
type returnSite struct {
	context   int
	pc        uint16
	path      branchPath
	state     mapper.Snapshot
	registers registers
	ram       unique.Handle[ramReturn]
	// inlineSize is the number of operand bytes after the call instruction.
	inlineSize uint16
	// tail marks the site of a jump. The exits of the jumped-to code are
	// exits of the call context of the jump.
	tail        bool
	speculative bool
}

// functionExit keeps return targets, guessed paths, and loop paths separate.
// A nonzero continuation resumes the caller at that address.
type functionExit struct {
	state        mapper.Snapshot
	path         branchPath
	speculative  bool
	continuation uint16
}

// callSummary collects the callers of a function analysis and the mapper
// states and registers that its returns produce. The slices keep the order of
// discovery, so that the exploration order does not depend on map order.
type callSummary struct {
	entry      uint16
	entryState mapper.Snapshot
	returnPC   uint16
	obsolete   bool

	callers       []returnSite
	callerSet     set.Set[returnSite]
	bankCallers   []bankCaller
	bankCallerSet set.Set[bankCaller]

	demands      []demandID
	demandSet    set.Set[demandID]
	bankRequests map[bankRequest]*bankRequestValues

	exits     map[functionExit]registers
	exitOrder []functionExit

	savesStack bool // the function or a function that it called saved the stack pointer
}

// demand is a suspended path that needs the values of inherited mapper
// registers from the callers of a call context.
type demand struct {
	location flowLocation
	values   unique.Handle[registers]
	missing  uint8 // registers that the location state inherits from the context
}

// widenKey identifies a merge location. A known root can need a separate
// merge when one bank covers the full PRG address range.
type widenKey struct {
	physical    int
	context     int
	pc          uint16
	path        branchPath
	speculative bool
}

// demandID identifies a shared request. Cleanup keeps its source location.
type demandID int

// dependency is a set of values that a function analysis must get from its
// callers. The low byte holds mapper registers. The high byte holds CPU
// registers and the JSR return-address request.
type dependency uint16

// mappingTrace collects the mapper writes for all states that share one CPU
// mapping.
type mappingTrace struct {
	state        mapper.Snapshot
	stops        set.Set[uint16]
	staticStores set.Set[uint16]
}

// stopKey identifies a mapper write or call by its ROM offset and CPU address.
type stopKey struct {
	physical int
	address  uint16
}

// mappingExplorer follows control flow through mapper register writes.
//
// The exploration stops new work when it holds mappingLocationLimit
// locations, and then sets limited. Below that limit it terminates because
// all of its values are finite and only lose information when they are
// joined: a register has known bits and unknown bits, a mapper register is a
// masked bank number or unknown, and a function is analyzed once for each
// entry state and entry registers. A location is queued again only if the
// join of its registers drops known bits. Thus the number of known bits in
// the state bounds the number of repeats.
//
// A function analysis inherits the bank registers, latches, and CPU registers
// of its callers. A function depends on an inherited CPU value when it writes
// the value to a mapper register or uses it in an indirect address. RAM
// stores retain references to these CPU values. The analysis stops on that path,
// and the callers call the function again with the value. The dependencies of
// a function only grow, so that each function is analyzed for a small number
// of entry states.
//
// Short bank helpers and indirect addresses can request RAM inputs
// from callers. Requests also pass through nested calls. The number of input
// variants bounds these function analyses. Replaced analyses release their
// states when the location limit is reached, but keep their code addresses.
//
// Code that needs an inherited mapper register, to read an instruction or to
// know the effect of a register write, does not make the function depend on
// it. The path is suspended, and the callers supply their values. Callers that
// inherit the register themselves ask their own callers. The path continues
// once for each value, and the value is bound: a return gives the caller its
// own value again. Thus only the code after the suspension is analyzed for
// each value. The exits of all values return to all callers, which can add
// states that some callers do not reach.
//
// A jump to another CPU window starts an analysis of the target like a call.
// Its exits are exits of the code that jumps. Thus code that many functions
// jump to, for example a bank switch routine in the fixed bank, is analyzed
// once for each entry state, and not once for each function that jumps to it.
// A jump supplies its local stack values to the target. The target stays in
// the same CPU call frame and can read those values before it returns.
//
// A location in one call context that the exploration reaches in more than
// widenLimit mapper states continues in one joined state. The joined state
// has unknown values in place of the registers that differ. Functions that
// select banks and return give the code after each call many states, and
// without the join, the exploration would analyze the rest of each function
// once for each state.
type mappingExplorer struct {
	mem              *mapper.Mapper
	hints            mapper.ExplorationHints
	stopAtUnofficial bool

	seen        map[flowLocation]registers
	pending     []flowWork
	retiredCode set.Set[callEntry]
	limited     bool
	ramSeen     map[ramLocation]registers
	ramPending  []ramWork

	traces           map[mapper.Mapping]*mappingTrace
	probes           map[callEntry]codeProbe // ROM and mapper state do not change during a probe
	markedDispatches set.Set[callEntry]

	loopPaths        map[loopOrigin]*loopPaths
	loopCursorPaths  map[loopCursor]branchPath
	localLoopPaths   map[branchPath]int
	counterLoops     map[branchPath]counterLoop // loop range of each counter loop path
	dispatchPrefixes set.Set[loopOrigin]
	nextLoopPath     branchPath

	views           *mapper.ViewBuilder
	marks           map[callEntry]mapper.LocationKind // entries and calls of the static analysis
	indirectTargets set.Set[callEntry]
	stops           map[stopKey]uint8 // windows that each mapper write changes
	// returnStops holds a window only if all observed returns change its bank.
	returnStops map[stopKey]uint8
	inlineStops set.Set[stopKey]

	callTarget     set.Set[uint16] // functions that a jsr calls
	contexts       map[callKey]int
	summaries      []*callSummary
	functions      map[uint16][]int // contexts of each function entry
	needs          map[uint16]dependency
	cpuVariants    map[callKey]*cpuInputVariants
	retiredCallers map[uint16][]returnSite

	// IDs stay valid until exploration ends. Cleanup can run while a caller
	// iterates a request list.
	demandValues     []demand
	demandIDs        map[demand]demandID
	rootBankRequests map[bankRequest]*bankRequestValues

	// widened holds the joined state of each location that reached
	// widenLimit states. stateCounts counts the states of each location.
	widened     map[widenKey]mapper.Snapshot
	stateCounts map[widenKey]int

	// modes are the values of the mode registers that the program writes, in
	// order of discovery. Code that runs with an unknown mode is deferred and
	// continues in these modes. Programs keep the mode constant, so the other
	// modes would only add code that the program does not run.
	modes        []mapper.Snapshot
	modeSet      set.Set[mapper.Snapshot]
	deferred     []flowWork
	deferredDone int // deferred code before this index was resolved in all modes
	ramModes     []mapper.Snapshot
	ramModeSet   set.Set[mapper.Snapshot]
	ramDeferred  []flowWork

	ramNeeds    map[mapper.InstructionLocation]ramInputs
	ramVariants map[callKey]*ramInputVariants
	ramHelpers  map[callEntry]ramHelperKind

	ramRecords          map[mapper.InstructionLocation]ramRecordAccess
	ramRecordContexts   map[int]ramRecordAccess
	returnedWordTables  map[[2]uint16][]returnedWordTable
	returnedWordTargets set.Set[callEntry]
	dataPointerPaths    map[dataPointerPage]branchPath

	ramInterrupts      []ramInterruptTarget
	ramPrograms        []mapper.RAMInterruptProgram
	interruptPointers  map[callEntry][]interruptPointer
	indirectInterrupts []indirectInterruptTarget
	interruptPaths     map[indirectInterruptTarget]branchPath
}

func newMappingExplorer(mem *mapper.Mapper, hints mapper.ExplorationHints, stopAtUnofficial bool) *mappingExplorer {
	return &mappingExplorer{
		mem:              mem,
		hints:            hints,
		stopAtUnofficial: stopAtUnofficial,

		seen:        make(map[flowLocation]registers),
		retiredCode: set.New[callEntry](),

		traces: make(map[mapper.Mapping]*mappingTrace),
		probes: make(map[callEntry]codeProbe),

		views:       mem.NewViewBuilder(),
		marks:       make(map[callEntry]mapper.LocationKind),
		stops:       make(map[stopKey]uint8),
		returnStops: make(map[stopKey]uint8),
		inlineStops: set.New[stopKey](),

		callTarget:     set.New[uint16](),
		contexts:       make(map[callKey]int),
		functions:      make(map[uint16][]int),
		needs:          make(map[uint16]dependency),
		retiredCallers: make(map[uint16][]returnSite),

		demandIDs: make(map[demand]demandID),

		widened:     make(map[widenKey]mapper.Snapshot),
		stateCounts: make(map[widenKey]int),

		modeSet:    set.New[mapper.Snapshot](),
		ramModeSet: set.New[mapper.Snapshot](),

		ramNeeds:    make(map[mapper.InstructionLocation]ramInputs),
		ramVariants: make(map[callKey]*ramInputVariants),
		ramHelpers:  make(map[callEntry]ramHelperKind),
	}
}

func (ex *mappingExplorer) explore(ctx context.Context) error {
	for {
		for (len(ex.pending) > 0 || len(ex.ramPending) > 0) && !ex.limited {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("exploring mapper states: %w", err)
			}
			if len(ex.ramPending) > 0 {
				work := ex.ramPending[len(ex.ramPending)-1]
				ex.ramPending = ex.ramPending[:len(ex.ramPending)-1]
				ex.stepRAM(work)

				continue
			}

			work := ex.pending[len(ex.pending)-1]
			ex.pending = ex.pending[:len(ex.pending)-1]
			ex.step(work)
		}

		if ex.limited || !ex.resolveDeferred() {
			return nil
		}
	}
}

// resolveDeferred resolves the deferred code in all modes if the program
// writes no mode. It reports whether it queued work.
func (ex *mappingExplorer) resolveDeferred() bool {
	if len(ex.modes) > 0 || ex.deferredDone == len(ex.deferred) {
		return false
	}
	for _, work := range ex.deferred[ex.deferredDone:] {
		ex.resolveBanks(work)
	}

	ex.deferredDone = len(ex.deferred)

	return len(ex.pending) > 0
}

// deferMode defers code that runs with an unknown mode. It continues in each
// mode that the program writes.
func (ex *mappingExplorer) deferMode(work flowWork) {
	ex.deferred = append(ex.deferred, work)
	for _, modes := range ex.modes {
		ex.enqueueModes(work, modes)
	}
}

// observeModes records the modes of a state that a register write produced.
// The deferred code continues in new modes. A guessed mode is no evidence
// of a mode that the program writes.
func (ex *mappingExplorer) observeModes(state mapper.Snapshot) {
	modes := ex.mem.Modes(state)
	if ex.mem.UnknownModes(modes) != 0 || ex.mem.GuessedModes(state) != 0 || ex.modeSet.Contains(modes) {
		return
	}
	ex.modeSet.Add(modes)
	ex.modes = append(ex.modes, modes)
	for _, work := range ex.deferred {
		ex.enqueueModes(work, modes)
	}
}

func (ex *mappingExplorer) enqueueModes(work flowWork, modes mapper.Snapshot) {
	next := work.location
	next.state = ex.mem.WithModes(next.state, modes)
	ex.markFlow(next, next.pc, ex.entryKind(next))
	ex.enqueue(next, work.registers)
}

func (ex *mappingExplorer) step(work flowWork) {
	loc := work.location
	if !ex.currentInputs(loc.context) {
		return
	}

	ins, ok := readFlowInstruction(ex.mem, loc.state, loc.pc)
	if !ok {
		ex.resolve(work)
		return
	}
	loc.speculative = ex.speculativeCode(loc)
	work.location = loc
	ex.executeInstruction(work, ins)
}

func (ex *mappingExplorer) executeInstruction(work flowWork, ins flowInstruction) {
	work.registers = normalizeRegisters(work.registers)
	loc := work.location
	if !ex.allowedInstruction(loc, ins) {
		return
	}
	if ex.isCallEntry(loc) {
		ex.markFlow(loc, loc.pc, mapper.CallLocation)
	}

	next := loc
	next.pc += uint16(ins.size)
	next.branch = false

	if ex.requireInputs(work, ins) {
		return
	}
	if ex.followIndexedMapperWrite(work, ins) {
		return
	}

	if ex.followLatchRead(work, next, ins) || ex.followMapperWrite(work, next, ins) {
		return
	}

	if ex.requireReadBanks(work, ins) {
		return
	}

	switch ins.op.Instruction.Name {
	case cpu6502.StaName, cpu6502.StxName, cpu6502.StyName:
		trace := ex.trace(loc.state)
		trace.staticStores.Add(loc.pc)

		if trace.stops.Contains(loc.pc) {
			ex.markFlow(loc, next.pc, mapper.EntryLocation)
		}
	}

	ex.observeRAMRecord(work, ins)
	regs := ins.apply(ex.mem, loc.state, work.registers)
	if ex.observeRAMInterrupt(work, ins, regs) {
		return
	}
	ex.followTableDataPointers(loc, next, regs, ins)
	ex.rememberReturnedWordTable(loc, next, regs, ins)
	ex.followInstruction(loc, next, regs, ins)
}

// speculativeCode reports whether the instruction depends on a bank guess.
func (ex *mappingExplorer) speculativeCode(loc flowLocation) bool {
	if loc.speculative {
		return true
	}
	return !ex.knownCode(loc.state, loc.pc)
}

// readDepends returns the inherited registers that select the bank of the
// ROM data that an instruction reads. A known indexed pointer uses its
// effective address. An unknown absolute index uses the base address.
func (ex *mappingExplorer) readDepends(state mapper.Snapshot, ins flowInstruction, regs registers) uint8 {
	if state.Inherited() == 0 {
		return 0
	}
	switch ins.op.Addressing {
	case cpu6502.AbsoluteAddressing, cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing,
		cpu6502.IndirectAddressing, cpu6502.IndirectXAddressing, cpu6502.IndirectYAddressing:
	default:
		return 0
	}

	switch ins.op.Instruction.Name {
	case cpu6502.StaName, cpu6502.StxName, cpu6502.StyName, cpu6502.JmpName, cpu6502.JsrName:
		if ins.op.Addressing != cpu6502.IndirectAddressing {
			return 0
		}
	}

	address, known := ins.address(regs)
	if !known {
		address = ins.operand
	}

	return ex.mem.Depends(state, address)
}

// resolve continues at a program counter in a window that an unknown bank
// register selects, once in each bank that the register can select. Code in
// an unknown mode continues in the modes that the program writes.
func (ex *mappingExplorer) resolve(work flowWork) {
	if ex.mem.UnknownModes(work.location.state) != 0 {
		for i := range uint16(3) {
			if _, mapped := ex.mem.ReadSnapshot(work.location.state, work.location.pc+i); !mapped {
				ex.deferMode(work)
				return
			}
		}
	}

	ex.resolveBanks(work)
}

// resolveBanks continues at a program counter in each bank that the unknown
// registers can select. Values that the callers supply are bound.
func (ex *mappingExplorer) resolveBanks(work flowWork) {
	loc := work.location
	var depends uint8
	for i := range uint16(3) {
		if _, mapped := ex.mem.ReadSnapshot(loc.state, loc.pc+i); !mapped {
			depends |= ex.mem.Depends(loc.state, loc.pc+i)
		}
	}

	if depends != 0 {
		if !ex.requireMapperInputs(loc, depends) {
			ex.suspend(work, depends)
		}

		return
	}
	if _, mapped := ex.mem.ReadSnapshot(loc.state, loc.pc); mapped {
		return
	}

	for _, state := range ex.guess(ex.mem.ResolveGuess(loc.state, loc.pc), loc) {
		next := loc
		next.state = state
		ex.enqueue(next, work.registers)
	}
}

// guess returns the states that hold plausible code at the location. The
// program does not tell which bank it selects, and banks that do not hold
// code at the address are data.
func (ex *mappingExplorer) guess(states []mapper.Snapshot, loc flowLocation) []mapper.Snapshot {
	states = slices.DeleteFunc(states, func(state mapper.Snapshot) bool {
		return !ex.plausibleCode(state, loc.pc)
	})
	kind := ex.entryKind(loc)
	for _, state := range states {
		loc.state = state
		ex.markFlow(loc, loc.pc, kind)
	}

	return states
}

// isCallEntry reports whether the location is the start of a called function.
func (ex *mappingExplorer) isCallEntry(loc flowLocation) bool {
	return loc.branch && loc.context != rootContext && ex.summaries[loc.context].entry == loc.pc &&
		ex.callTarget.Contains(loc.pc)
}

// entryKind returns the mark kind of a location that starts a code path.
func (ex *mappingExplorer) entryKind(loc flowLocation) mapper.LocationKind {
	if ex.isCallEntry(loc) {
		return mapper.CallLocation
	}

	return mapper.EntryLocation
}

// knownCode reports whether the address is mapped without bank guesses.
func (ex *mappingExplorer) knownCode(state mapper.Snapshot, address uint16) bool {
	_, known := ex.mem.ReadSnapshot(state.WithoutGuesses(), address)
	return known
}

// hintedCode reports whether the hints mark the address as code in the state.
func (ex *mappingExplorer) hintedCode(state mapper.Snapshot, address uint16) bool {
	physical := physicalOffset(ex.views.Mapping(state), address)
	return ex.isCodeCandidate(ex.codeHint(address), physical)
}

// plausibleCode reports whether the bytes at the address decode as code. It
// decodes instructions and follows branches and direct jumps in the same
// CPU window. It rejects
// unofficial instructions, BRK, and absolute addresses that programs do not
// use. Data that is read as code commonly contains such instructions.
func (ex *mappingExplorer) plausibleCode(state mapper.Snapshot, pc uint16) bool {
	key := callEntry{
		state: state,
		pc:    pc,
	}
	if plausible, ok := ex.probes[key]; ok {
		return bool(plausible)
	}
	prefix := ex.hintedCode(state, pc) || ex.plausibleTransferPrefix(state, pc)
	plausible := prefix && ex.plausiblePath(state, pc, set.New[uint16]())
	if len(ex.probes) < mappingLocationLimit {
		ex.probes[key] = codeProbe(plausible)
	}

	return plausible
}

// plausiblePath shares one instruction budget with all branch paths. It
// checks the instructions after a branch before the branch target. A long
// target path can use the complete budget, and the bytes directly after the
// start are the best evidence.
func (ex *mappingExplorer) plausiblePath(state mapper.Snapshot, pc uint16, seen set.Set[uint16]) bool {
	pending := []uint16{pc}
	for len(pending) != 0 && seen.Size() < plausibleInstructions {
		targets, ok := ex.plausibleLinearPath(state, pending[0], seen)
		if !ok {
			return false
		}

		pending = append(pending[1:], targets...)
	}

	return true
}

// plausibleLinearPath checks the instructions from pc to the end of a linear
// path. It follows direct jumps in the same CPU window and returns the
// targets of the branches on the path.
func (ex *mappingExplorer) plausibleLinearPath(state mapper.Snapshot, pc uint16,
	seen set.Set[uint16]) ([]uint16, bool) {

	var targets []uint16
	followJumps := true
	for seen.Size() < plausibleInstructions {
		if seen.Contains(pc) {
			return targets, true
		}
		seen.Add(pc)
		if _, mapped := ex.mem.ReadSnapshot(state, pc); !mapped {
			return targets, true // The next window has an unknown bank.
		}
		ins, ok := readFlowInstruction(ex.mem, state, pc)
		if !ok || !ex.plausibleProbeInstruction(state, pc, ins, seen, followJumps) {
			return nil, false
		}
		if ex.endsInlineCall(state, ins, followJumps) {
			return targets, true
		}
		followJumps = followJumps && !ex.changesJumpMapping(ins)
		if target, ok := plausibleBranchTarget(pc, ins, followJumps); ok {
			targets = append(targets, target)
		}

		switch ins.op.Instruction.Name {
		case cpu6502.RtsName, cpu6502.RtiName:
			return targets, true

		case cpu6502.JmpName:
			if followJumps && ins.op.Addressing == cpu6502.AbsoluteAddressing && pc/windowSize == ins.operand/windowSize {
				pc = ins.operand
				continue
			}
			return targets, true
		}

		pc += uint16(ins.size)
	}

	return targets, true
}

// changesJumpMapping reports instructions that can change a later jump's
// mapping. The exploration follows these with CPU and mapper register state.
func (ex *mappingExplorer) changesJumpMapping(ins flowInstruction) bool {
	switch ins.op.Instruction.Name {
	case cpu6502.JsrName:
		return true

	case cpu6502.StaName, cpu6502.StxName, cpu6502.StyName:
		address, _, known := ins.store(registers{})
		return !known || ex.mem.IsRegister(address)

	default:
		return false
	}
}

func (ex *mappingExplorer) followInstruction(loc, next flowLocation, regs registers, ins flowInstruction) {
	switch ins.op.Instruction.Name {
	case cpu6502.JsrName:
		ex.call(loc, next.pc, ins.operand, regs)

	case cpu6502.RtsName:
		ex.followReturn(loc, regs)

	case cpu6502.JmpName:
		ex.markKnownDispatchEntries(loc, regs, ins)
		target, known := ins.jumpTarget(ex.mem, loc.state, regs)
		if !known {
			ex.followAdjacentJumpVectors(loc, next, regs, ins)
			ex.followSplitDispatch(loc, next, regs, ins)
			return
		}
		if target == loc.pc && ins.op.Addressing == cpu6502.AbsoluteAddressing {
			ex.followWaitLoop(loc, regs)
		}

		ex.followJumpTarget(loc, next, regs, ins, target)

	case cpu6502.RtiName, cpu6502.BrkName, cpu6502.KilName:
		return

	case cpu6502.TsxName:
		ex.markStackSave(loc, next.pc)
		ex.enqueueFrom(loc, next, regs)

	default:
		if ins.op.Addressing != cpu6502.RelativeAddressing {
			ex.enqueueFrom(loc, next, regs)
			return
		}
		ex.followBranch(loc, next, regs, ins)
	}
}

func (ex *mappingExplorer) followJumpTarget(loc, next flowLocation, regs registers, ins flowInstruction,
	target uint16) {

	if ex.followRAMJump(loc, target, regs) {
		return
	}
	if ins.op.Addressing == cpu6502.IndirectAddressing && ex.followInlineReturn(loc, target, regs) {
		return
	}
	if ins.op.Addressing == cpu6502.IndirectAddressing {
		ex.recordIndirectTarget(loc, target)
		ex.seedReturnedWordTargets(loc, ins, target)
	}

	if target/windowSize != loc.pc/windowSize {
		ex.jump(loc, target, regs)
		return
	}
	if ins.op.Addressing == cpu6502.IndirectAddressing {
		ex.markFlow(loc, target, mapper.EntryLocation)
	}

	next.pc = target
	next.branch = true
	next.path = ex.inlineLoopPath(loc, next, regs)
	ex.enqueueFrom(loc, next, regs)
}

func (ex *mappingExplorer) followBranch(loc, next flowLocation, regs registers, ins flowInstruction) {
	if ex.followCopyLoop(loc, next, regs, ins) {
		return
	}
	// A branch with known flags has one successor. The other successor
	// can be code on another path, which the static analysis finds.
	taken, known := ins.branchOutcome(regs)
	if known && !taken {
		ex.markUntakenBranch(loc, next, ins)
	}

	continuation := regs
	continuation.condition = ex.successorCondition(loc, next.pc, ins.op.Instruction.Name, false)
	exitFirst := !known && ex.forwardLoopExit(loc, next, ins)
	if exitFirst {
		// The work queue is a stack. Queue the loop continuation first.
		// Its merge must not remove the index of an earlier loop exit.
		next.path = ex.loopBranchPath(loc, next, regs, ins)
		ex.enqueueFrom(loc, next, continuation)
	}

	if taken || !known {
		branch := next
		branch.pc = ins.branchTarget(next.pc)
		branch.branch = true
		if exitFirst {
			branch.path = next.path | 1
		}

		if known {
			regs = ex.pollingLoopRegisters(loc, branch.pc, regs)
		}

		regs.condition = ex.successorCondition(loc, branch.pc, ins.op.Instruction.Name, true)

		path := ex.inlineLoopPath(loc, branch, regs)
		if path == branch.path {
			path = ex.counterLoopPath(loc, branch, regs)
		}

		branch.path = path
		ex.enqueueFrom(loc, branch, regs)
	}

	if !exitFirst && (!taken || !known) {
		ex.enqueueFrom(loc, next, continuation)
	}
}

// enqueueFrom enqueues a successor of an instruction. A successor in another
// CPU window can be in another bank view, so it is an entry of the static
// analysis. An edge from outside a counter loop to its start leaves the
// counter path of an earlier run of the loop.
func (ex *mappingExplorer) enqueueFrom(loc, next flowLocation, regs registers) {
	next.path = ex.loopEntryPath(loc, next)
	if next.pc/windowSize != loc.pc/windowSize {
		next.state = ex.mem.ForgetGuesses(next.state, next.pc)
		ex.markFlow(next, next.pc, mapper.EntryLocation)
	}

	ex.enqueue(next, regs)
}

// jump analyzes the code at a jump target like a function. Code that many
// functions jump to is analyzed once per entry state, and its returns are
// returns of each function that jumps to it.
// The target receives local stack values from the same CPU call frame.
func (ex *mappingExplorer) jump(loc flowLocation, target uint16, regs registers) {
	if !ex.allowedTransferTarget(loc.state, target, loc.speculative) {
		return
	}
	state := loc.state
	if target/windowSize != loc.pc/windowSize {
		state = ex.mem.ForgetGuesses(state, target)
		loc.state = state
		ex.markFlow(loc, target, mapper.EntryLocation)
	}

	ex.callFrom(target, returnSite{
		context:     loc.context,
		path:        loc.path,
		pc:          target,
		state:       state,
		registers:   regs,
		tail:        true,
		speculative: loc.speculative,
	})
}

// call analyzes the called function once per entry state and entry registers.
// The exits of the analysis continue at the return site of every caller.
func (ex *mappingExplorer) call(loc flowLocation, returnPC, target uint16, regs registers) {
	if !ex.allowedTransferTarget(loc.state, target, loc.speculative) {
		return
	}
	ex.callTarget.Add(target)
	inlineSize := ex.inlineCallDataSize(loc.state, target)
	ex.callFrom(target, returnSite{
		context:     loc.context,
		path:        loc.path,
		pc:          returnPC + inlineSize,
		state:       loc.state,
		registers:   regs,
		inlineSize:  inlineSize,
		speculative: loc.speculative,
	})
}

// callFrom starts the analysis of a function for one call site. The entry state
// and registers only hold the values that the function depends on.
func (ex *mappingExplorer) callFrom(target uint16, site returnSite) {
	if !ex.currentInputs(site.context) {
		return
	}
	needs := ex.needs[target]
	state := ex.mem.Inherit(site.state, uint8(needs))
	entry := callEntry{
		state:       state,
		pc:          target,
		speculative: site.speculative,
	}
	regs, ready := ex.callRegisters(entry, site)
	if !ready {
		return
	}

	key := callKey{
		inputs:    needs,
		entry:     entry,
		registers: regs,
	}
	key = ex.callStack(key, site)
	key = ex.widenCallInputs(key, site.state)
	regs = key.registers
	id, ok := ex.contexts[key]
	if !ok {
		id = len(ex.summaries)
		ex.contexts[key] = id
		ex.functions[target] = append(ex.functions[target], id)
		ex.summaries = append(ex.summaries, &callSummary{
			entry:         target,
			entryState:    entry.state,
			returnPC:      key.returnPC,
			callerSet:     set.New[returnSite](),
			bankCallerSet: set.New[bankCaller](),
			demandSet:     set.New[demandID](),
			exits:         make(map[functionExit]registers),
			savesStack:    key.savesStack,
		})
	}

	summary := ex.summaries[id]
	if !summary.callerSet.Contains(site) {
		summary.callerSet.Add(site)
		summary.callers = append(summary.callers, site)
		ex.returnStackSave(summary, site)
		for _, exit := range summary.exitOrder {
			ex.returnTo(site, exit, summary.exits[exit])
		}

		ex.addBankCaller(id, site)
	}

	ex.enqueue(flowLocation{
		context:     id,
		state:       state,
		pc:          target,
		branch:      true,
		speculative: site.speculative,
	}, regs)
}

// suspend stops a path that needs inherited mapper registers. The callers of
// the call context supply the values.
func (ex *mappingExplorer) suspend(work flowWork, needs uint8) {
	ex.addDemand(work.location.context, demand{
		location: work.location,
		values:   shareRegisters(work.registers),
		missing:  needs,
	})
}

// addDemand adds a demand to a call context and serves it with the known
// callers. Later callers serve it when they call the context.
func (ex *mappingExplorer) addDemand(context int, d demand) {
	if context == rootContext || !ex.currentInputs(context) || !ex.currentInputs(d.location.context) {
		return
	}
	id := ex.shareDemand(d)
	summary := ex.summaries[context]
	if summary.demandSet.Contains(id) {
		return
	}
	summary.demandSet.Add(id)
	summary.demands = append(summary.demands, id)

	for _, site := range summary.bankCallers {
		ex.serve(site, d)
	}
}

// serve binds the values of a caller in the suspended path. If the caller
// inherits some of the values itself, the demand goes to its own callers. If
// the caller does not know a value, the path continues in each bank that
// holds plausible code, with the guessed value bound.
func (ex *mappingExplorer) serve(site bankCaller, d demand) {
	if !ex.currentInputs(site.context) || !ex.currentInputs(d.location.context) {
		return
	}
	needs := d.missing
	state := ex.mem.Bind(d.location.state, site.state, needs)
	d.location.state = state
	d.missing &= site.state.Inherited()
	if d.missing != 0 {
		ex.addDemand(site.context, d)
		return
	}
	if ex.repeatBankRequest(d, needs) {
		return
	}
	regs := d.registerValues()

	pc := d.location.pc
	if ex.knownCode(state, pc) {
		// Execute a known bank before widening again. Otherwise the same
		// demand can repeat without decoding this caller's instruction.
		// Guessed banks still use widening to bound speculative paths.
		ex.enqueueResolved(d.location, regs)
		return
	}
	if _, mapped := ex.mem.ReadSnapshot(state, pc); mapped {
		if !ex.losesWidenedMapping(d.location) {
			ex.enqueue(d.location, regs)
			return
		}
	}

	candidates := ex.guess(ex.mem.ResolveBound(state, pc, needs), d.location)
	for _, candidate := range candidates {
		d.location.state = candidate
		ex.enqueue(d.location, regs)
	}
}

// losesWidenedMapping reports whether the state merge would unmap this
// instruction. A plausible guessed entry must remain available to the
// static analysis when the exploration cannot decode it.
func (ex *mappingExplorer) losesWidenedMapping(loc flowLocation) bool {
	key := ex.wideningKey(loc)
	state, ok := ex.widened[key]
	if !ok {
		return false
	}
	_, mapped := ex.mem.ReadSnapshot(ex.mem.Widen(state, loc.state), loc.pc)

	return !mapped
}

// depend adds values that the function of a call context needs from its
// callers. All callers of the function call it again with these values.
func (ex *mappingExplorer) depend(context int, needs dependency) {
	if context == rootContext {
		return
	}

	entry := ex.summaries[context].entry
	previous := ex.needs[entry]
	if previous|needs == previous {
		return
	}
	ex.needs[entry] = previous | needs
	ex.invalidateInputs(entry)

	for _, site := range ex.functionCallers(entry) {
		ex.callFrom(entry, site)
	}
}

// ret records the exit of a function analysis and continues at all its callers.
func (ex *mappingExplorer) ret(loc flowLocation, regs registers) {
	if loc.context == rootContext {
		return
	}

	summary := ex.summaries[loc.context]
	if target, known := regs.stack.returnTarget(); known && summary.returnPC != 0 && target == summary.returnPC {
		regs.stack = regs.stack.pop().pop()
	}

	ex.recordReturn(loc, regs, 0)
}

func (ex *mappingExplorer) recordReturn(loc flowLocation, regs registers, continuation uint16) {
	if loc.context == rootContext {
		return
	}
	if ex.requireValueInputs(loc, regs.derivedReturnInputs()) {
		return
	}
	summary := ex.summaries[loc.context]
	path := loc.path
	if _, local := ex.localLoopPaths[path]; local {
		path = 0
	}

	exit := functionExit{
		state:        loc.state,
		path:         path,
		speculative:  loc.speculative,
		continuation: continuation,
	}
	if previous, ok := summary.exits[exit]; ok {
		regs = joinRegisters(previous, regs)
		if regs == previous {
			return
		}
	} else {
		summary.exitOrder = append(summary.exitOrder, exit)
	}

	summary.exits[exit] = regs

	for _, site := range summary.callers {
		ex.returnStackSave(summary, site)
		ex.returnTo(site, exit, regs)
	}
}

// returnTo continues after a call in the mapper state that the function
// returned in. Inherited values get the values of the caller. Guessed banks
// of other windows than the window of the return address are forgotten.
func (ex *mappingExplorer) returnTo(site returnSite, exit functionExit, regs registers) {
	if !ex.currentInputs(site.context) {
		return
	}
	if site.ram != (unique.Handle[ramReturn]{}) {
		ex.returnToRAM(site, exit, regs)
		return
	}
	// A function without a local split returns to the caller's loop path.
	if site.tail {
		returned := composeRegisters(site.registers, regs)
		returned.stack = regs.stack.resolve(site.registers)
		loc := flowLocation{
			context:     site.context,
			path:        cmp.Or(exit.path, site.path),
			state:       ex.mem.Compose(site.state, exit.state),
			pc:          site.pc,
			speculative: site.speculative || exit.speculative,
		}
		if exit.continuation != 0 {
			ex.recordReturn(loc, returned, exit.continuation)
		} else {
			ex.ret(loc, returned)
		}

		return
	}
	ex.returnToROM(site, exit, regs)
}

func (ex *mappingExplorer) returnToROM(site returnSite, exit functionExit, regs registers) {
	pc := cmp.Or(exit.continuation, site.pc)
	state := ex.mem.ForgetGuesses(ex.mem.Compose(site.state, exit.state), pc)
	if pc == site.pc && site.inlineSize == 0 && !site.speculative && ex.knownCode(site.state, site.callAddress()) {
		ex.markMirroredReturn(site.state, state, pc)
	}

	site.speculative = site.speculative || exit.speculative
	if pc != site.pc {
		ex.stopInlineCall(site)
	} else {
		ex.addReturnStop(site, state)
	}

	kind := ex.returnKind(site, state, pc)
	if kind == mapper.SpeculativeLocation && !ex.hintedCode(state, pc) && !ex.plausibleCode(state, pc) {
		return
	}

	loc := flowLocation{
		context:     site.context,
		path:        cmp.Or(exit.path, site.path),
		state:       state,
		pc:          pc,
		branch:      site.speculative,
		speculative: site.speculative,
	}
	ex.markFlow(loc, pc, kind)
	ex.enqueue(loc, composeRegisters(site.registers, regs))
}

// returnKind marks a new return bank as speculative when the caller's bank
// or the path was a guess. The code probe did not check this continuation.
func (ex *mappingExplorer) returnKind(site returnSite, state mapper.Snapshot, pc uint16) mapper.LocationKind {
	if site.speculative {
		return mapper.SpeculativeLocation
	}
	before := ex.views.Mapping(site.state)
	after := ex.views.Mapping(state)
	window := pc / windowSize
	if after[window] < 0 || before[window] == after[window] {
		return mapper.EntryLocation
	}
	if ex.knownCode(site.state, site.callAddress()) {
		return mapper.EntryLocation
	}
	return mapper.SpeculativeLocation
}

// callAddress returns the address of the call instruction of the site.
// The JSR instruction has three bytes and precedes the inline operand bytes.
func (site returnSite) callAddress() uint16 {
	return site.pc - 3 - site.inlineSize
}

// addReturnStop records a call that returns into another physical bank.
// An unknown or speculative return, or a return to the old bank, keeps the continuation.
func (ex *mappingExplorer) addReturnStop(site returnSite, state mapper.Snapshot) {
	before := ex.views.Mapping(site.state)
	address := site.callAddress()
	physical, ok := before.Physical(address)
	if !ok {
		return
	}
	key := stopKey{
		physical: physical,
		address:  address,
	}
	window := site.pc / windowSize
	after := ex.views.Mapping(state)
	var changed uint8
	if !site.speculative && before[window] >= 0 && after[window] >= 0 && before[window] != after[window] {
		changed = 1 << window
	}

	if previous, exists := ex.returnStops[key]; exists {
		changed &= previous
	}

	ex.returnStops[key] = changed
}

func (ex *mappingExplorer) followWrite(loc, next flowLocation, regs registers, address uint16, value knownByte) {
	trace := ex.trace(loc.state)
	trace.stops.Add(loc.pc)

	// An indexed store can reach RAM on another path. Keep that continuation
	// in the current mapping as well as the mapper write's successors.
	if trace.staticStores.Contains(loc.pc) {
		ex.markFlow(loc, next.pc, mapper.EntryLocation)
	}

	before := ex.views.Mapping(loc.state)
	var changed uint8
	// Code in a guessed bank can be data. Its mode writes are guesses.
	knownCode := ex.knownCode(loc.state, loc.pc)
	for index, state := range ex.writeStates(loc.state, address, value) {
		if !knownCode || loc.speculative {
			state = ex.mem.GuessModes(state)
			state = ex.mem.GuessRAMModes(state)
		}

		ex.observeModes(state)
		ex.observeRAMModes(state)
		changed |= before.Changed(ex.views.Mapping(state))
		if knownCode && !loc.speculative {
			ex.markMirroredReturn(loc.state, state, next.pc)
		}

		// The first state uses the written value. A second state is the
		// result of a bus conflict on a board with unknown wiring. It is a
		// guess, because the written value differs from the ROM byte, and a
		// program for a board with bus conflicts writes the same value.
		next.speculative = loc.speculative || index > 0
		next.state = state
		next.branch = before.Changed(ex.views.Mapping(state))&(1<<(next.pc/windowSize)) != 0
		if next.branch && next.speculative && !ex.plausibleWriteContinuation(next) {
			continue
		}
		ex.markFlow(next, next.pc, mapper.EntryLocation)
		ex.enqueue(next, regs)
	}

	ex.addStop(loc, changed)
}

// plausibleWriteContinuation checks a new bank selected by guessed code.
// A bank write does not prove that the new bytes are executable code.
func (ex *mappingExplorer) plausibleWriteContinuation(next flowLocation) bool {
	return ex.hintedCode(next.state, next.pc) || ex.plausibleCode(next.state, next.pc)
}

// stopAt records a mapper access in the trace and the CPU windows that it changes.
func (ex *mappingExplorer) stopAt(loc flowLocation, windows uint8) {
	ex.trace(loc.state).stops.Add(loc.pc)
	ex.addStop(loc, windows)
}

// addStop records the CPU windows that a mapper write changes.
func (ex *mappingExplorer) addStop(loc flowLocation, windows uint8) {
	physical, ok := ex.views.Mapping(loc.state).Physical(loc.pc)
	if !ok {
		return
	}
	key := stopKey{
		physical: physical,
		address:  loc.pc,
	}
	ex.stops[key] |= windows
}

// mark records an address where the static analysis of a bank view starts.
func (ex *mappingExplorer) mark(state mapper.Snapshot, address uint16, kind mapper.LocationKind) {
	key := callEntry{
		state: state,
		pc:    address,
	}
	ex.marks[key] = max(ex.marks[key], kind)
}

// markFlow keeps the origin of a path when its code enters a known bank.
func (ex *mappingExplorer) markFlow(loc flowLocation, address uint16, kind mapper.LocationKind) {
	if loc.speculative {
		if kind == mapper.CallLocation {
			kind = mapper.SpeculativeCallLocation
		} else {
			kind = mapper.SpeculativeLocation
		}
	}

	ex.mark(loc.state, address, kind)
}

// writeStates returns the mapper states after a register write. A write of a
// value with unknown bits makes the registers that depend on them unknown.
func (ex *mappingExplorer) writeStates(state mapper.Snapshot, address uint16, value knownByte) []mapper.Snapshot {
	if !value.known() {
		next, _ := ex.mem.WritePartial(state, address, value.value, value.mask)
		return []mapper.Snapshot{next}
	}

	var states []mapper.Snapshot
	for next := range ex.mem.WriteCandidates(state, address, value.value) {
		if !slices.Contains(states, next) {
			states = append(states, next)
		}
	}

	return states
}

func (ex *mappingExplorer) enqueue(loc flowLocation, regs registers) {
	if !ex.isExecutable(loc.pc) {
		return
	}
	loc = ex.widen(loc)
	ex.enqueueResolved(loc, regs)
}

// enqueueResolved records a state after widening or after a caller supplies
// the values that a widened state needs. Equal work is not repeated.
func (ex *mappingExplorer) enqueueResolved(loc flowLocation, regs registers) {
	if ex.limited || !ex.isExecutable(loc.pc) || !ex.currentInputs(loc.context) {
		return
	}
	if previous, ok := ex.seen[loc]; ok {
		regs = joinRegisters(previous, regs)
		if regs == previous {
			return
		}
	}

	if len(ex.seen)+len(ex.ramSeen) >= mappingLocationLimit {
		ex.retireAnalyses()
	}

	if len(ex.seen)+len(ex.ramSeen) >= mappingLocationLimit {
		ex.limited = true
		return
	}

	ex.seen[loc] = regs
	ex.pending = append(ex.pending, flowWork{
		location:  loc,
		registers: regs,
	})
}

// widen joins the mapper states of a location that has more than widenLimit
// states. The joined state has unknown values in place of the registers that
// differ. The code that needs one of these registers guesses its banks
// again. A guessed bank of a widened location is not explored further, but
// its mark gives the static analysis of the bank an entry.
func (ex *mappingExplorer) widen(loc flowLocation) flowLocation {
	key := ex.wideningKey(loc)
	if state, ok := ex.widened[key]; ok {
		loc.state = ex.mem.Widen(state, loc.state)
		ex.widened[key] = loc.state
		return loc
	}
	if _, ok := ex.seen[loc]; ok {
		return loc
	}
	ex.stateCounts[key]++
	if ex.stateCounts[key] > widenLimit {
		ex.widened[key] = loc.state
	}

	return loc
}

// isExecutable reports whether an address can hold code that the exploration follows.
func (ex *mappingExplorer) isExecutable(address uint16) bool {
	if address < prgStartAddress || address >= cpu6502.InterruptVectorStartAddress {
		return false
	}

	return ex.codeHint(address) != program.DataOffset
}

// trace returns the trace of the mapping that the state belongs to.
func (ex *mappingExplorer) trace(state mapper.Snapshot) *mappingTrace {
	key := ex.views.Mapping(state)
	if trace, ok := ex.traces[key]; ok {
		return trace
	}

	trace := &mappingTrace{
		state:        state,
		stops:        set.New[uint16](),
		staticStores: set.New[uint16](),
	}
	ex.traces[key] = trace
	ex.seedHints(state, key)

	return trace
}

// exploreInterrupts explores the interrupt handlers. An interrupt can occur in
// each state of the program, so the handlers start in the common state of all
// explored states. New states and RAM interrupt targets start another round.
// Each bank register of the common state changes at most twice, from no value
// to one value and then to unknown. Each observed RAM target is seeded once
// for each common state. A full state budget still records handler entries
// for the output parser, without adding exploration states.
func (ex *mappingExplorer) exploreInterrupts(ctx context.Context) error {
	seeded := set.New[interruptSeed]()
	for {
		common := ex.mem.CommonState(ex.states())
		seed := interruptSeed{
			state:   common,
			targets: len(ex.ramInterrupts) + len(ex.indirectInterrupts),
		}
		if seeded.Contains(seed) {
			return nil
		}
		seeded.Add(seed)

		for _, state := range ex.mem.ResolveState(common, cpu6502.InterruptVectorStartAddress) {
			ex.seedVectors(state, interruptVectors...)
		}

		if ex.limited {
			return nil
		}
		if err := ex.explore(ctx); err != nil {
			return err
		}
	}
}

// states yields the explored mapper states that hold no inherited registers.
func (ex *mappingExplorer) states() iter.Seq[mapper.Snapshot] {
	return func(yield func(mapper.Snapshot) bool) {
		for entry := range ex.retiredCode {
			if entry.state.Inherited() == 0 && !yield(entry.state) {
				return
			}
		}

		for loc := range ex.seen {
			if loc.state.Inherited() == 0 && !yield(loc.state) {
				return
			}
		}
	}
}

func (ex *mappingExplorer) hasHints() bool {
	return ex.hints.CodeHint != nil || len(ex.hints.CodeDataLog) > 0
}

func (ex *mappingExplorer) codeHint(address uint16) program.OffsetType {
	if ex.hints.CodeHint == nil {
		return program.UnknownOffset
	}

	return ex.hints.CodeHint(address)
}

// unexplored returns the entries whose address the exploration did not reach
// in the state of the entry.
func (ex *mappingExplorer) unexplored(entries []mapper.Entry) []mapper.Entry {
	if len(entries) == 0 {
		return nil
	}

	reached := ex.exploredCode()
	var result []mapper.Entry
	for _, entry := range entries {
		key := callEntry{
			state:       entry.State,
			pc:          entry.Address,
			speculative: entry.Speculative,
		}
		if reached.Contains(key) {
			continue
		}
		key.speculative = false
		if !entry.Speculative || !reached.Contains(key) {
			result = append(result, entry)
		}
	}

	return result
}

// seedEntries enqueues code addresses that have no known caller. Their
// registers are unknown.
func (ex *mappingExplorer) seedEntries(entries []mapper.Entry) {
	for _, entry := range entries {
		if entry.Vector != 0 {
			ex.seedRAMInterruptHint(entry)
			continue
		}
		if !ex.allowedTransferTarget(entry.State, entry.Address, entry.Speculative) {
			continue
		}
		ex.trace(entry.State)
		loc := flowLocation{
			context:     rootContext,
			state:       entry.State,
			pc:          entry.Address,
			branch:      true,
			speculative: entry.Speculative,
		}
		ex.markFlow(loc, entry.Address, mapper.EntryLocation)
		ex.enqueue(loc, registers{})
		ex.deferRAMModes(flowWork{
			location: loc,
		})
	}
}

// seedVectors enqueues the handlers of the vectors in the state.
func (ex *mappingExplorer) seedVectors(state mapper.Snapshot, vectors ...uint16) {
	ex.trace(state)

	for _, vector := range vectors {
		entry, _ := ex.readVector(state, vector)
		ex.seedRAMInterrupt(state, entry)

		ex.mark(state, entry, mapper.HandlerLocation)
		ex.enqueue(flowLocation{
			context: rootContext,
			state:   state,
			pc:      entry,
		}, registers{})
	}
}

// seedHints enqueues the start of every code run that the CPU annotations or
// the code data log mark as code.
func (ex *mappingExplorer) seedHints(state mapper.Snapshot, key mapper.Mapping) {
	if !ex.hasHints() {
		return
	}

	continuation := false

	for address := uint16(prgStartAddress); address < cpu6502.InterruptVectorStartAddress; address++ {
		hint := ex.codeHint(address)
		if !ex.isCodeCandidate(hint, physicalOffset(key, address)) {
			continuation = false
			continue
		}

		ins, ok := readFlowInstruction(ex.mem, state, address)
		if !ok {
			continuation = false
			continue
		}

		if !continuation {
			ex.mark(state, address, mapper.EntryLocation)
			ex.enqueue(flowLocation{
				context: rootContext,
				state:   state,
				pc:      address,
			}, registers{})
		}

		_, terminal := cpu6502.NotExecutingFollowingOpcodeInstructions[ins.op.Instruction.Name]
		continuation = !terminal && ins.op.Instruction.Name != cpu6502.KilName

		if ex.stopAtUnofficial && stopAtUnofficialInstruction(ins.op.Instruction, false, hint) {
			continuation = false
		}

		// Match sequential code decoding so operands do not become new roots.
		address += uint16(ins.size - 1)
	}
}

func (ex *mappingExplorer) isCodeCandidate(hint program.OffsetType, physical int) bool {
	if hint == program.DataOffset {
		return false
	}

	return hint == program.CodeOffset || ex.cdlCode(physical)
}

func (ex *mappingExplorer) cdlCode(physical int) bool {
	if physical < 0 || physical >= len(ex.hints.CodeDataLog) {
		return false
	}

	return ex.hints.CodeDataLog[physical]&codedatalog.Code != 0
}

// results groups the explored code by bank view. The view builder needs the
// locations in a fixed order, so the locations are added in sorted order.
func (ex *mappingExplorer) results() mapper.Exploration {
	code := ex.exploredCode()
	for _, entry := range set.SortedFunc(code, compareCallEntries) {
		kind := mapper.CodeLocation
		if entry.speculative {
			kind = mapper.SpeculativeCodeLocation
		}

		ex.views.Add(entry.state, entry.pc, kind)
	}

	for _, mark := range slices.SortedFunc(maps.Keys(ex.marks), compareCallEntries) {
		ex.views.Add(mark.state, mark.pc, ex.marks[mark])
	}

	for _, target := range set.SortedFunc(ex.indirectTargets, compareCallEntries) {
		ex.views.AddIndirectTarget(target.state, target.pc)
	}

	// Stops are only safe when every successor was explored. A write that
	// changes no window is no stop.
	var stops []mapper.Stop
	if !ex.limited {
		changes := maps.Clone(ex.stops)
		for key, windows := range ex.returnStops {
			changes[key] |= windows
		}

		for key, windows := range changes {
			if windows == 0 {
				continue
			}
			stops = append(stops, mapper.Stop{
				Physical: key.physical,
				Address:  key.address,
				Windows:  windows,
				Inline:   ex.inlineStops.Contains(key),
			})
		}

		slices.SortFunc(stops, func(a, b mapper.Stop) int {
			return cmp.Or(cmp.Compare(a.Physical, b.Physical), cmp.Compare(a.Address, b.Address))
		})
	}

	views := ex.views.Views()
	interrupts := ex.ramInterruptEntries()
	for i := range views {
		views[i].RAMInterrupts = interrupts
	}

	return mapper.Exploration{
		Views:   views,
		Stops:   stops,
		Limited: ex.limited,
	}
}

// compareCallEntries orders entries by address and state.
func compareCallEntries(a, b callEntry) int {
	order := cmp.Or(cmp.Compare(a.pc, b.pc), mapper.CompareSnapshots(a.state, b.state))
	if order != 0 || a.speculative == b.speculative {
		return order
	}
	if a.speculative {
		return 1
	}
	return -1
}

// physicalOffset returns the ROM offset behind a CPU address, or -1 if the window is unmapped.
func physicalOffset(key mapper.Mapping, address uint16) int {
	base := key[address/windowSize]
	if base < 0 {
		return -1
	}

	return base + int(address%windowSize)
}

func mapperDependency(registers uint8) dependency {
	return dependency(registers)
}

func cpuDependency(register valueSource) dependency {
	if register < entryA || register > entryY {
		return 0
	}
	return 1 << (8 + register - entryA)
}

// plausibleBranchTarget returns the target of a branch that the probe checks.
// The probe does not follow a branch to another CPU window, or a branch after
// an instruction that can change the mapping.
func plausibleBranchTarget(pc uint16, ins flowInstruction, follow bool) (uint16, bool) {
	if !follow || ins.op.Addressing != cpu6502.RelativeAddressing {
		return 0, false
	}
	target := ins.branchTarget(pc + uint16(ins.size))

	return target, target/windowSize == pc/windowSize
}

// plausibleOperand reports whether an absolute operand addresses memory that
// NES programs use: RAM, the first register of each PPU register mirror,
// the APU and I/O registers, and cartridge memory. An indirect jump probe
// excludes the unused CPU test and expansion addresses of supported mappers.
func plausibleOperand(ins flowInstruction) bool {
	switch ins.op.Addressing {
	case cpu6502.IndirectAddressing:
		return ins.operand < 0x4018 || ins.operand >= 0x6000

	case cpu6502.AbsoluteAddressing, cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing:
	default:
		return true
	}

	address := ins.operand
	switch {
	case ins.op.Instruction.Name == cpu6502.JsrName || ins.op.Instruction.Name == cpu6502.JmpName:
		return address >= 0x6000
	case address < 0x0800, address >= 0x2000 && address < 0x2008,
		address >= 0x4000 && address < 0x4018, address >= 0x6000:
		return true
	default:
		return false
	}
}

func plausibleInstruction(ins flowInstruction) bool {
	return !isUnofficialInstruction(ins.op.Instruction) && ins.op.Instruction.Name != cpu6502.BrkName &&
		plausibleOperand(ins)
}
