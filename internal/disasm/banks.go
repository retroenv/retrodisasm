package disasm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/retroenv/retrodisasm/internal/emulation"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/log"
	"github.com/retroenv/retrogolib/set"
)

// analyze runs the full analysis for the mapping state of this disassembler.
func (dis *Disasm) analyze(ctx context.Context) (*program.Program, error) {
	if err := dis.discover(ctx); err != nil {
		return nil, err
	}

	// Post-process architecture-specific patterns after all branch destinations are known
	if err := dis.arch.PostProcessCode(); err != nil {
		return nil, fmt.Errorf("post-processing code: %w", err)
	}

	dis.mapper.ClassifyRemainingAsData()
	dis.applyAnnotations()

	if err := dis.vars.Process(dis.codeBaseAddress); err != nil {
		return nil, fmt.Errorf("processing variables: %w", err)
	}
	dis.constants.Process()
	dis.processJumpDestinations()

	if err := dis.applyConfiguredOperands(); err != nil {
		return nil, err
	}
	if err := dis.applyConfiguredData(); err != nil {
		return nil, err
	}

	app, err := dis.convertToProgram()
	if err != nil {
		return nil, err
	}

	if dis.config != nil {
		if err := dis.assignConfiguredSymbols(app); err != nil {
			return nil, err
		}
		dis.pruneUnusedConfigSymbols(app)
		if err := validateConfiguredSymbols(app); err != nil {
			return nil, err
		}
	}

	return app, nil
}

// analyzeMappings explores the bank mappings, analyzes each bank view, and
// merges the results into one program.
func (dis *Disasm) analyzeMappings(ctx context.Context) (*program.Program, error) {
	if dis.mapper.StateCount() == 1 {
		entries, err := dis.emulationHints(ctx)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			dis.emulated = append(dis.emulated, entry.Address)
		}

		return dis.analyze(ctx)
	}
	explorer, ok := dis.arch.(mappingExplorer)
	if !ok || dis.newArchitecture == nil {
		return nil, errors.New("architecture does not support mapping exploration")
	}

	hints, err := dis.explorationHints(ctx)
	if err != nil {
		return nil, err
	}

	// The static analysis of a view follows jump tables, which the
	// exploration does not decode. These destinations are explored in a new
	// round, until no round finds new destinations. A round only analyzes the
	// views that changed since the previous round.
	rounds := &mappingRounds{
		seeded:     set.New[explorationKey](),
		discovered: make(map[mapper.ViewKey]viewDiscovery),
	}
	for round := 1; ; round++ {
		exploration, err := explorer.ExploreMappings(ctx, dis.mapper, hints)
		if err != nil {
			return nil, fmt.Errorf("exploring mappings: %w", err)
		}
		rounds.retainEntries(&exploration)
		index := newExplorationIndex(exploration)
		entries, analyzed, err := dis.discoverViews(ctx, exploration, index, rounds)
		if err != nil {
			return nil, err
		}

		dis.logger.Debug("Mapping exploration round",
			log.Int("views", len(exploration.Views)),
			log.Int("analyzed", analyzed),
			log.Int("entries", len(entries)),
			log.Bool("limited", exploration.Limited))

		// New destinations can reach code that the previous round's location
		// limit excluded. A limited round needs a primary destination or an
		// interrupt origin to continue. Each round keeps the same location limit.
		if round == mappingRoundLimit || !mappingRoundHasNextEntries(entries, exploration.Limited) {
			if exploration.Limited {
				dis.logger.Warn("Mapper exploration limit reached; some bank code can be missing")
			}

			return dis.mergeViews(ctx, exploration, index)
		}
		hints.Entries = append(hints.Entries, entries...)
	}
}

// discoverViews analyzes the views that changed since the previous round. It
// returns the static destinations that the exploration does not know and the
// number of analyzed views.
func (dis *Disasm) discoverViews(ctx context.Context, exploration mapper.Exploration, index *explorationIndex,
	rounds *mappingRounds) ([]mapper.Entry, int, error) {

	var entries []mapper.Entry
	analyzed := 0
	for _, view := range exploration.Views {
		stops := index.viewStops(view.Mapping)
		result, ok := rounds.discovered[view.Key()]
		if !ok || !result.matches(view, stops) || !slices.Equal(result.physicalCode, index.physicalCodeList) ||
			!slices.Equal(result.knownPhysicalCode, index.knownPhysicalCodeList) {

			discovered, err := dis.discoverView(ctx, view, index, stops)
			if err != nil {
				return nil, 0, err
			}
			result = discovered
			result.view = view
			result.stops = stops
			result.physicalCode = index.physicalCodeList
			result.knownPhysicalCode = index.knownPhysicalCodeList
			rounds.discovered[view.Key()] = result
			analyzed++
		}

		entries = append(entries, index.newEntries(dis.mapper, view, result.destinations, rounds.seeded)...)
	}

	entries = append(entries, dis.viewCallbackEntries(exploration.Views, index, rounds)...)

	return entries, analyzed, nil
}

// explorationHints returns the hints of the exploration. With emulation
// enabled, the code that the emulator executes is part of the hints.
func (dis *Disasm) explorationHints(ctx context.Context) (mapper.ExplorationHints, error) {
	hints := mapper.ExplorationHints{
		CodeDataLog: dis.cdlFlags,
	}
	if dis.config != nil {
		hints.CodeHint = dis.mappingCodeHint
	}

	entries, err := dis.emulationHints(ctx)
	if err != nil {
		return hints, err
	}
	hints.Emulated = entries

	return hints, nil
}

// emulationHints returns the code starts of the emulation. It returns no
// entries when the emulation is disabled or fails.
func (dis *Disasm) emulationHints(ctx context.Context) ([]mapper.Entry, error) {
	if dis.options.EmulateFrames == 0 {
		return nil, nil
	}

	entries, err := dis.emulationEntries(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		// The emulation only adds hints. The static analysis does not need it.
		dis.logger.Warn("Emulation failed, continuing without emulation hints", log.Err(err))
		return nil, nil
	}
	return entries, nil
}

// emulationEntries runs the program in an emulator and returns the executed
// code starts as exploration entries. Starts in a mapping that the mapper
// model cannot select are ignored.
func (dis *Disasm) emulationEntries(ctx context.Context) ([]mapper.Entry, error) {
	result, err := emulation.Run(ctx, dis.cart, emulation.Options{
		Frames:  dis.options.EmulateFrames,
		Timeout: emulationTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("emulating program: %w", err)
	}
	dis.executed = &executedCode{
		opcodes:      set.NewFromSlice(result.Code),
		views:        result.Views,
		operandViews: result.OperandViews,
		operands:     set.NewFromSlice(result.Operands),
		frames:       result.Frames,
	}

	states := make(map[mapper.Mapping]mapper.Snapshot)
	var entries []mapper.Entry
	ignored := 0
	for _, start := range result.Starts {
		state, ok := states[start.Mapping]
		if !ok {
			if state, ok = dis.mapper.MappingState(start.Mapping); !ok {
				ignored++
				continue
			}
			states[start.Mapping] = state
		}

		entries = append(entries, mapper.Entry{
			State:   state,
			Address: start.Address,
		})
	}

	dis.logger.Debug("Emulated program",
		log.Uint64("frames", result.Frames),
		log.Int("starts", len(result.Starts)),
		log.Int("ignored", ignored),
		log.Int("mappings", len(states)))

	return entries, nil
}

// mergeViews analyzes every view and merges the results into one program.
func (dis *Disasm) mergeViews(ctx context.Context, exploration mapper.Exploration,
	index *explorationIndex) (*program.Program, error) {

	if len(exploration.Views) == 0 {
		return dis.analyze(ctx)
	}

	merger := newProgramMerger()
	// The interrupt vectors end at the last CPU address.
	if physical, ok := dis.mapper.Mapping(dis.mapper.PowerOn()).Physical(0xffff); ok {
		merger.vectors = physical
	}

	for _, view := range exploration.Views {
		next, err := dis.newViewAnalysis(ctx, view, index, index.viewStops(view.Mapping))
		if err != nil {
			return nil, err
		}
		app, err := next.analyze(ctx)
		if err != nil {
			return nil, fmt.Errorf("analyzing bank %d at $%04X: %w", view.Bank, view.Origin, err)
		}
		if err := qualifyBankSymbols(app); err != nil {
			return nil, err
		}
		merger.add(app, view.Key(), view.Known, len(view.Hints))
	}

	if err := dis.fillAliasViews(ctx, exploration, index, merger); err != nil {
		return nil, err
	}

	app := merger.result(dis.cart.PRG)
	if err := validateConfiguredSymbols(app); err != nil {
		return nil, err
	}
	return app, nil
}

// discoverView follows the code of a view and returns the code addresses that
// the exploration did not reach.
func (dis *Disasm) discoverView(ctx context.Context, view mapper.View, index *explorationIndex,
	stops []uint16) (viewDiscovery, error) {

	next, err := dis.newViewAnalysis(ctx, view, index, stops)
	if err != nil {
		return viewDiscovery{}, err
	}
	if err := next.discover(ctx); err != nil {
		return viewDiscovery{}, fmt.Errorf("analyzing bank %d at $%04X: %w", view.Bank, view.Origin, err)
	}
	result := viewDiscovery{
		destinations: next.unexploredEntries(),
	}
	if callbacks, ok := next.arch.(ramCallbacks); ok {
		result.callbacks = callbacks.RAMCallbacks()
	}

	return result, nil
}

// viewCallbackEntries returns the code addresses that one view stores in a
// RAM pointer when an indirect jump of another view reads this pointer. RAM
// is the same in all views. The address must map to the same ROM bytes in
// both views, so that the target does not depend on a bank guess. A target
// that one view connects with its own store and jump is already code in
// that view, and it is not returned.
func (dis *Disasm) viewCallbackEntries(views []mapper.View, index *explorationIndex,
	rounds *mappingRounds) []mapper.Entry {

	connected := set.New[int]()
	for _, view := range views {
		for _, target := range rounds.discovered[view.Key()].callbacks.Connected {
			if physical, ok := view.Mapping.Physical(target); ok {
				connected.Add(physical)
			}
		}
	}

	var entries []mapper.Entry
	for _, use := range views {
		uses := rounds.discovered[use.Key()].callbacks.Uses
		if len(uses) == 0 {
			continue
		}

		var destinations []explorationDestination
		for _, store := range views {
			if store.Key() == use.Key() {
				continue
			}
			for _, callback := range rounds.discovered[store.Key()].callbacks.Stores {
				physical, ok := sameViewBytes(use, store, callback.Target)
				if ok && slices.Contains(uses, callback.Pointer) && !connected.Contains(physical) {
					destinations = append(destinations, explorationDestination{
						address: callback.Target,
					})
				}
			}
		}

		entries = append(entries, index.newEntries(dis.mapper, use, destinations, rounds.seeded)...)
	}

	return entries
}

// newViewAnalysis returns a disassembler for one view. Its mapper maps the
// windows that all states of the view map equally. Its entry points are the
// entries of the exploration in the view.
func (dis *Disasm) newViewAnalysis(ctx context.Context, view mapper.View, index *explorationIndex,
	stops []uint16) (*Disasm, error) {

	opts := dis.options
	opts.CodeDataLog = nil
	next, err := newWithMapper(dis.logger, dis.newArchitecture(), dis.cart, opts,
		dis.fileWriterConstructor, dis.mapper.NewView(view.State, view.Mapping))
	if err != nil {
		return nil, err
	}

	next.mapper.ApplyViewCodeDataLog(dis.cdlFlags, view.Key())
	if dis.annotationsFilename != "" {
		if err := next.ApplyAnnotations(dis.annotationsFilename); err != nil {
			return nil, err
		}
	}

	next.mappingStops = set.NewFromSlice(stops)
	next.explored = index.code
	next.entryOnly = index.entryOnly
	next.knownExplored = index.knownCode
	next.exploredPhysical = index.physicalCode
	next.knownPhysical = index.knownPhysicalCode
	next.explorationComplete = index.complete
	next.speculativeCalls = set.NewFromSlice(view.Calls)
	next.indirectTargets = set.NewFromSlice(view.IndirectTargets)
	next.deferInferred = true
	next.deferPendingCode = true
	next.executed = dis.executed
	if recorder, ok := next.arch.(ramInterruptRecorder); ok {
		recorder.SetRAMInterrupts(view.RAMInterrupts)
	}

	// Decode the vector paths before additional entries can claim their operands.
	for _, address := range view.Handlers {
		next.AddAddressToParse(address, address, 0, nil, false)
	}

	if err := next.followExecutionFlow(ctx); err != nil {
		return nil, err
	}
	// Mapped entries keep the operands that their control flow reaches.
	next.protectParsedOperands()
	if err := next.followMappedEntries(ctx, view.Entries); err != nil {
		return nil, err
	}
	// A late call must not split an instruction already parsed in this view.
	next.protectParsedOperands()
	if err := next.followViewCalls(ctx, view); err != nil {
		return nil, err
	}

	next.emulated = view.Hints
	next.retained = view.Retained
	next.speculative = view.Speculative
	next.retainedSpeculative = view.RetainedSpeculative
	if err := next.followExecutionFlow(ctx); err != nil {
		return nil, err
	}
	return next, nil
}

// discover follows the execution flow without converting the result.
func (dis *Disasm) discover(ctx context.Context) error {
	if err := dis.followCode(ctx); err != nil {
		return err
	}
	return dis.traceConfiguredCode(ctx)
}

// followCode parses primary paths, hints, retained paths, and module exports.
// Current speculative paths and inferred calls share address order.
// Calls found in these paths wait for the other initial entries.
// Historical paths follow them.
// This order keeps jump engine contexts and protects instruction operands.
func (dis *Disasm) followCode(ctx context.Context) error {
	if err := dis.followExecutionFlow(ctx); err != nil {
		return err
	}
	dis.protectedOperands = nil
	if err := dis.followCodeHints(ctx, dis.emulated); err != nil {
		return err
	}
	if err := dis.followRetainedCode(ctx); err != nil {
		return err
	}
	dis.deferPendingCode = false
	if err := dis.followExecutionFlow(ctx); err != nil {
		return err
	}
	if err := dis.followFallbackCode(ctx); err != nil {
		return err
	}
	dis.historicalFlow = true
	defer func() { dis.historicalFlow = false }()

	return dis.followSpeculativeCode(ctx, dis.retainedSpeculative)
}

// followFallbackCode finishes primary code before uncertain entries. Guessed
// roots and deferred calls then use the same address order. Calls found in
// these paths stay in the later inferred queue.
func (dis *Disasm) followFallbackCode(ctx context.Context) error {
	dis.fallbackEntries = dis.inferredEntries
	dis.inferredEntries = nil
	slices.SortFunc(dis.fallbackEntries, compareFallbackEntries)
	for _, address := range dis.speculative {
		dis.addFallbackEntry(inferredEntry{
			address: address,
			seed:    true,
		})
	}

	dis.deferInferred = false
	dis.protectParsedOperands()
	defer func() {
		dis.speculativeFlow = false
		dis.protectedOperands = nil
	}()

	return dis.followExecutionFlow(ctx)
}

func (dis *Disasm) followCodeHints(ctx context.Context, entries []uint16) error {
	if len(entries) == 0 {
		return nil
	}

	for _, address := range entries {
		info := dis.mapper.OffsetInfo(address)
		if info == nil || info.CodeHint == program.DataOffset ||
			info.IsType(parsedEntryTypes) && !dis.executedInstructionInOperand(address) {

			continue
		}
		// An execution hint or an earlier known entry takes priority over
		// inferred data. Function references own two bytes and keep their type.
		info.ClearType(program.DataOffset)
		dis.requeueEntry(address)
		if dis.protectedOperands != nil {
			// Parse each retained entry before adding the next entry.
			if err := dis.followExecutionFlow(ctx); err != nil {
				return err
			}
		}
	}

	return dis.followExecutionFlow(ctx)
}

// followSpeculativeCode fills gaps without splitting instructions that the
// other entries reached. Its branches cannot create entries in these operands.
func (dis *Disasm) followSpeculativeCode(ctx context.Context, entries []uint16) error {
	if len(entries) == 0 {
		return nil
	}
	dis.speculativeFlow = true
	defer func() { dis.speculativeFlow = false }()
	previousDefer := dis.deferInferred
	dis.deferInferred = true
	defer func() { dis.deferInferred = previousDefer }()
	dis.protectParsedOperands()
	defer func() { dis.protectedOperands = nil }()
	for _, address := range entries {
		if !dis.queueSpeculativeEntry(address) {
			continue
		}
		// Finish this entry before another seed can claim its operands.
		if err := dis.followExecutionFlow(ctx); err != nil {
			return err
		}
	}

	dis.deferInferred = previousDefer

	return dis.followExecutionFlow(ctx)
}

func (dis *Disasm) queueSpeculativeEntry(address uint16) bool {
	info := dis.mapper.OffsetInfo(address)
	if info == nil || info.CodeHint == program.DataOffset || info.IsType(parsedEntryTypes) ||
		dis.IsProtectedOperand(address) {

		return false
	}
	if dis.speculativeCalls.Contains(address) {
		info.SetType(program.CallDestination)
		dis.branchDestinations.Add(address)
	}

	dis.requeueEntry(address)

	return true
}

// requeueEntry removes the parse state of the address and queues it again
// as a new entry.
func (dis *Disasm) requeueEntry(address uint16) {
	dis.offsetsParsed.Remove(address)
	dis.offsetsToParseAdded.Remove(address)
	dis.AddAddressToParse(address, address, 0, nil, false)
}

func (dis *Disasm) mappingCodeHint(address uint16) program.OffsetType {
	for _, rng := range dis.config.Data {
		if address >= rng.Start && address <= rng.End {
			return program.DataOffset
		}
	}

	for _, rng := range dis.config.Code {
		if address >= rng.Start && address <= rng.End {
			return program.CodeOffset
		}
	}

	return program.UnknownOffset
}

const (
	// mappingRoundLimit bounds the number of exploration rounds.
	mappingRoundLimit = 8

	// emulationTimeout bounds the wall-clock time of the emulation.
	emulationTimeout = 5 * time.Minute

	// parsedEntryTypes mark an offset that a parsed record owns. An entry
	// list does not queue such an offset again.
	parsedEntryTypes = program.CodeOffset | program.CodeAsData | program.FunctionReference | program.JumpTable
)

// mappingRounds holds the results of the static analysis between the
// exploration rounds.
type mappingRounds struct {
	seeded      set.Set[explorationKey]
	discovered  map[mapper.ViewKey]viewDiscovery
	inlineStops map[mapper.InstructionLocation]mapper.Stop
}

// mappingExplorer is implemented by architectures that find the bank mappings to trace.
type mappingExplorer interface {
	ExploreMappings(context.Context, *mapper.Mapper, mapper.ExplorationHints) (mapper.Exploration, error)
}

type ramInterruptRecorder interface {
	SetRAMInterrupts(entries []mapper.RAMInterruptProgram)
}

// ramCallbacks returns the RAM callback results of the analysis of a view.
type ramCallbacks interface {
	RAMCallbacks() mapper.RAMCallbacks
}

// viewDiscovery holds the code addresses that the analysis of a view found
// and the exploration did not reach.
type viewDiscovery struct {
	view         mapper.View
	stops        []uint16
	destinations []explorationDestination

	callbacks mapper.RAMCallbacks

	physicalCode      []int
	knownPhysicalCode []int
}

// explorationKey identifies an exploration entry by its ROM offset and CPU
// address. An entry in a window that the view does not map is identified by
// the view.
type explorationKey struct {
	physical    int
	view        mapper.ViewKey
	address     uint16
	speculative bool
	origin      mapper.RAMInterruptOrigin
}

// explorationIndex holds the instructions that the exploration decoded, by
// ROM offset and CPU address, and the bank changes that stop static flow.
type explorationIndex struct {
	code      set.Set[uint64]
	entryOnly set.Set[uint64]
	knownCode set.Set[uint64]
	stops     []mapper.Stop
	complete  bool

	physicalCode          set.Set[int]
	knownPhysicalCode     set.Set[int]
	physicalCodeList      []int
	knownPhysicalCodeList []int
}

func newExplorationIndex(exploration mapper.Exploration) *explorationIndex {
	index := &explorationIndex{
		code:              set.New[uint64](),
		entryOnly:         set.New[uint64](),
		knownCode:         set.New[uint64](),
		stops:             exploration.Stops,
		complete:          !exploration.Limited,
		physicalCode:      set.New[int](),
		knownPhysicalCode: set.New[int](),
	}
	analyzed := set.New[uint64]()
	for _, view := range exploration.Views {
		entryOnly := set.NewFromSlice(view.EntryOnly)
		for _, address := range view.Code {
			if physical, ok := view.Mapping.Physical(address); ok {
				key := codeKey(physical, address)
				index.code.Add(key)
				index.physicalCode.Add(physical)
				if entryOnly.Contains(address) {
					index.entryOnly.Add(key)
				} else {
					analyzed.Add(key)
				}
			}
		}

		for _, address := range view.KnownCode {
			if physical, ok := view.Mapping.Physical(address); ok {
				index.knownCode.Add(codeKey(physical, address))
				index.knownPhysicalCode.Add(physical)
			}
		}
	}

	for key := range analyzed {
		index.entryOnly.Remove(key)
	}

	index.physicalCodeList = set.Sorted(index.physicalCode)
	index.knownPhysicalCodeList = set.Sorted(index.knownPhysicalCode)

	return index
}

// matches checks the inputs of one CPU view. The caller also checks physical
// code evidence, because another origin can supply a conditional target.
func (vd viewDiscovery) matches(view mapper.View, stops []uint16) bool {
	return vd.view.Mapping == view.Mapping && vd.view.State == view.State &&
		slices.Equal(vd.view.Handlers, view.Handlers) &&
		slices.Equal(vd.view.RAMInterrupts, view.RAMInterrupts) &&
		slices.Equal(vd.view.Entries, view.Entries) && slices.Equal(vd.view.Calls, view.Calls) &&
		slices.Equal(vd.view.Hints, view.Hints) && slices.Equal(vd.view.Speculative, view.Speculative) &&
		slices.Equal(vd.view.KnownCode, view.KnownCode) &&
		slices.Equal(vd.view.EntryOnly, view.EntryOnly) &&
		slices.Equal(vd.view.IndirectTargets, view.IndirectTargets) &&
		slices.Equal(vd.view.Retained, view.Retained) &&
		slices.Equal(vd.view.RetainedSpeculative, view.RetainedSpeculative) &&
		slices.Equal(vd.stops, stops)
}

// viewStops returns the CPU addresses of the mapper writes that change a
// window that the mapping maps.
func (ei *explorationIndex) viewStops(mapping mapper.Mapping) []uint16 {
	var stops []uint16
	mapped := mapping.Mapped()
	for _, stop := range ei.stops {
		if stop.Windows&mapped == 0 {
			continue
		}
		if physical, ok := mapping.Physical(stop.Address); ok && physical == stop.Physical {
			stops = append(stops, stop.Address)
		}
	}

	return sortedUnique(stops)
}

// newEntries returns the destinations of a view that the exploration did not
// reach and that are not in seeded, and adds them to seeded. A destination
// that the view maps starts in the states that map the same ROM offset, so
// that the exploration does not guess registers that the view state does not
// hold.
func (ei *explorationIndex) newEntries(mem *mapper.Mapper, view mapper.View, destinations []explorationDestination,
	seeded set.Set[explorationKey]) []mapper.Entry {

	var entries []mapper.Entry
	for _, destination := range destinations {
		if len(destination.origins) == 0 {
			entries = append(entries, ei.destinationEntries(mem, view, destination, mapper.RAMInterruptOrigin{}, seeded)...)
		}

		for _, origin := range destination.origins {
			entries = append(entries, ei.destinationEntries(mem, view, destination, origin, seeded)...)
		}
	}

	return entries
}

func (ei *explorationIndex) destinationEntries(mem *mapper.Mapper, view mapper.View, dest explorationDestination,
	origin mapper.RAMInterruptOrigin, seeded set.Set[explorationKey]) []mapper.Entry {

	address := dest.address
	speculative := dest.speculative || origin.Vector != 0
	key := explorationKey{
		physical:    -1,
		view:        view.Key(),
		address:     address,
		speculative: speculative,
		origin:      origin,
	}
	// An unmapped destination keeps the other windows for its bank probe.
	states := []mapper.Snapshot{view.State}
	if physical, ok := view.Mapping.Physical(address); ok {
		if origin.Vector == 0 && (ei.knownCode.Contains(codeKey(physical, address)) ||
			dest.speculative && ei.code.Contains(codeKey(physical, address))) {

			return nil
		}
		key.physical = physical
		key.view = mapper.ViewKey{}
		states = resolveEntry(mem, view, address, physical)
	}

	if seeded.Contains(key) {
		return nil
	}
	known := key
	known.speculative = false
	if speculative && seeded.Contains(known) {
		return nil
	}
	seeded.Add(key)
	entries := make([]mapper.Entry, 0, len(states))
	for _, state := range states {
		entries = append(entries, mapper.Entry{
			State:           state,
			Address:         address,
			Speculative:     speculative,
			Vector:          origin.Vector,
			InterruptPrefix: origin.Prefix,
		})
	}

	return entries
}

// sameViewBytes returns the ROM offset of the address if two views map the
// address to the same ROM offset.
func sameViewBytes(first, second mapper.View, address uint16) (int, bool) {
	firstPhysical, firstMapped := first.Mapping.Physical(address)
	secondPhysical, secondMapped := second.Mapping.Physical(address)

	return firstPhysical, firstMapped && secondMapped && firstPhysical == secondPhysical
}

func mappingRoundHasNextEntries(entries []mapper.Entry, limited bool) bool {
	if !limited {
		return len(entries) != 0
	}
	for _, entry := range entries {
		if !entry.Speculative || entry.Vector != 0 {
			return true
		}
	}

	return false
}

// resolveEntry returns the states of a view that map the ROM offset at the
// address. If the view state has unknown modes, the states use the modes of
// the view states only. The view state shares the registers of all its
// states, for example of the power-on code before the mode write.
func resolveEntry(mem *mapper.Mapper, view mapper.View, address uint16, physical int) []mapper.Snapshot {
	if mem.UnknownModes(view.State) == 0 || len(view.Modes) == 0 {
		return mem.ResolveROM(mem.EntryState(view.State, address), address, physical)
	}
	var states []mapper.Snapshot
	for _, modes := range view.Modes {
		state := mem.EntryState(mem.WithModes(view.State, modes), address)
		states = append(states, mem.ResolveROM(state, address, physical)...)
	}

	return states
}

// codeKey returns the identity of an instruction by ROM offset and CPU address.
func codeKey(physical int, address uint16) uint64 {
	return uint64(physical)<<16 | uint64(address)
}

// qualifyBankSymbols adds the physical bank and CPU address to every label, so
// the same label name in different banks stays unique.
func qualifyBankSymbols(app *program.Program) error {
	names := make(map[string]string)

	for _, bank := range app.PRG {
		for _, info := range bank.Offsets {
			for _, name := range append(slices.Clone(info.Aliases), info.Label) {
				if name == "" {
					continue
				}
				// Vector-bank changes can assign one handler name to different
				// offsets in the same physical bank and at the same CPU origin.
				qualified := fmt.Sprintf("%s_bank%d_at%04x", name, bank.ID, info.Address)
				if previous, ok := names[name]; ok && previous != qualified {
					return fmt.Errorf("ambiguous ROM symbol %q within one mapping", name)
				}
				names[name] = qualified
			}
		}
	}

	for _, bank := range app.PRG {
		for i := range bank.Offsets {
			info := &bank.Offsets[i]
			info.Label = names[info.Label]
			for j, alias := range info.Aliases {
				info.Aliases[j] = names[alias]
			}

			info.Code = rewriteSymbols(info.Code, names)
		}
	}

	app.Handlers.NMI = rewriteSymbols(app.Handlers.NMI, names)
	app.Handlers.Reset = rewriteSymbols(app.Handlers.Reset, names)
	app.Handlers.IRQ = rewriteSymbols(app.Handlers.IRQ, names)

	for i := range app.SymbolGroups {
		for j, name := range app.SymbolGroups[i].Names {
			app.SymbolGroups[i].Names[j] = rewriteSymbols(name, names)
		}
	}

	return nil
}

// rewriteSymbols replaces every symbol in the expression that has an entry in names.
func rewriteSymbols(expression string, names map[string]string) string {
	var out strings.Builder

	for start := 0; start < len(expression); {
		if isSymbolSeparator(rune(expression[start])) {
			out.WriteByte(expression[start])
			start++
			continue
		}
		end := start + 1
		for end < len(expression) && !isSymbolSeparator(rune(expression[end])) {
			end++
		}

		token := expression[start:end]
		if replacement, ok := names[token]; ok && (start == 0 || expression[start-1] != '$') {
			token = replacement
		}

		out.WriteString(token)
		start = end
	}

	return out.String()
}

// convertOriginLabels turns the labels of a bank into address constants.
func convertOriginLabels(bank *program.PRGBank) {
	// A label at an alternate CPU origin cannot be defined at the canonical
	// output location. Preserve references as explicit address constants.
	for i := range bank.Offsets {
		info := &bank.Offsets[i]
		for _, name := range append(slices.Clone(info.Aliases), info.Label) {
			if name != "" {
				bank.Constants[name] = info.Address
			}
		}

		info.Label = ""
		info.Aliases = nil
	}
}

// splitLabeledRecords splits records at interior labels. An overlapping
// record keeps its own encoding.
func splitLabeledRecords(bank *program.PRGBank) {
	for i, info := range bank.Offsets {
		end := i + len(info.Data)

		for j := i + 1; j < end; j++ {
			if bank.Offsets[j].Label == "" && len(bank.Offsets[j].Aliases) == 0 {
				continue
			}

			for k := 0; k < len(info.Data); k++ {
				record := &bank.Offsets[i+k]
				if k != 0 && len(record.Data) != 0 {
					// Keep an overlapping record and all bytes that it owns.
					k += len(record.Data) - 1
					continue
				}

				record.Data = []byte{info.Data[k]}
				record.Type = program.CodeAsData | program.DataOffset
				record.Code = ""
			}

			break
		}
	}
}
