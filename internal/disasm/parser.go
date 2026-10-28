package disasm

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/set"
)

// AddAddressToParse adds an address to the list to be processed if the address has not been processed yet.
func (dis *Disasm) AddAddressToParse(address, context, from uint16, currentInstruction instruction.Instruction,
	isABranchDestination bool) {

	dis.reclaimSpeculativeOperands(from, dis.mapper.OffsetInfo(from))
	if !dis.canQueueAddress(address, from, currentInstruction, isABranchDestination) {
		return
	}
	offsetInfo := dis.mapper.OffsetInfo(address)
	dis.releaseExecutedOperand(address)
	setOffsetContext(offsetInfo, address, context, currentInstruction, isABranchDestination)

	if isABranchDestination {
		// Always add BranchFrom references when isABranchDestination is true.
		// Initialization calls pass isABranchDestination = false, so they're already filtered out.
		bankRef := offset.BankReference{
			Mapped:  dis.mapper.MappedBank(from),
			Address: from,
			Index:   dis.mapper.MappedBankIndex(from),
			Table:   currentInstruction == nil,
		}
		bankRef.ID = bankRef.Mapped.ID()
		offsetInfo.BranchFrom = append(offsetInfo.BranchFrom, bankRef)
		dis.branchDestinations.Add(address)
	}

	if !dis.followsExploredFlow(address, from, currentInstruction, isABranchDestination) {
		return
	}
	if isABranchDestination {
		dis.addExplorationEntry(address, from, currentInstruction == nil)
	}

	dis.recordSequentialAddress(address, currentInstruction, isABranchDestination)

	if dis.offsetsToParseAdded.Contains(address) {
		return
	}
	dis.offsetsToParseAdded.Add(address)

	// add instructions that follow a function call to a special queue with lower priority, to allow the
	// jump engine be detected before trying to parse the data following the call, which in case of a jump
	// engine is not code but pointers to functions.
	if currentInstruction != nil && currentInstruction.IsCall() {
		dis.functionReturnsToParse = append(dis.functionReturnsToParse, address)
		dis.functionReturnsToParseAdded.Add(address)
	} else {
		dis.offsetsToParse = append(dis.offsetsToParse, address)
	}
}

// AddInferredAddressToParse queues a weaker entry after ordinary code. The
// entry and its paths must not split instructions that were already parsed.
func (dis *Disasm) AddInferredAddressToParse(address, from uint16) {
	if !dis.isValidCodeAddress(address) {
		return
	}
	entry := inferredEntry{
		address: address,
		from:    from,
	}
	if dis.inferredEntriesAdded == nil {
		dis.inferredEntriesAdded = set.New[inferredEntry]()
	}

	if dis.inferredEntriesAdded.Contains(entry) {
		return
	}
	dis.inferredEntriesAdded.Add(entry)
	dis.inferredEntries = append(dis.inferredEntries, entry)
}

// DeleteFunctionReturnToParse deletes a function return address from the list of addresses to parse.
func (dis *Disasm) DeleteFunctionReturnToParse(address uint16) {
	dis.functionReturnsToParseAdded.Remove(address)
}

// IsExploredOpcode reports whether the mapping exploration decoded an
// instruction at the address in the mapped bank. Guessed paths supply
// evidence only during speculative analysis.
func (dis *Disasm) IsExploredOpcode(address uint16) bool {
	if dis.unreachableAddresses.Contains(address) {
		return false
	}
	physical, ok := dis.mapper.Resolve(address)
	code := dis.explored
	if !dis.speculativeFlow && dis.knownExplored != nil {
		code = dis.knownExplored
	}

	return ok && code.Contains(codeKey(physical, address))
}

// IsProtectedOperand keeps instruction operands out of both the parse queue
// and the entries supplied to later exploration rounds. In fallback phases,
// it also checks instructions parsed after the phase started.
func (dis *Disasm) IsProtectedOperand(address uint16) bool {
	if dis.IsExecutedOpcode(address) {
		return false
	}
	if dis.protectedOperands.Contains(address) || dis.IsExecutedOperand(address) || dis.isKnownExploredOperand(address) {
		return true
	}
	if dis.protectedOperands == nil {
		return false
	}
	info := dis.mapper.OffsetInfo(address)
	if info == nil || !info.IsType(program.CodeOffset) || len(info.Data) != 0 {
		return false
	}
	_, owner, found := dis.findInstructionOwner(address)

	return found && owner.Code != ""
}

// addFallbackEntry orders uncertain entries by address. An earlier entry
// must finish before a later entry can claim its operands.
func (dis *Disasm) addFallbackEntry(entry inferredEntry) {
	index, _ := slices.BinarySearchFunc(dis.fallbackEntries, entry, compareFallbackEntries)
	dis.fallbackEntries = slices.Insert(dis.fallbackEntries, index, entry)
}

func (dis *Disasm) releaseExecutedOperand(address uint16) {
	if !dis.executedInstructionInOperand(address) {
		return
	}
	dis.branchDestinations.Add(address)
	dis.splitParsedInstructionAtBranchDestination(address)
	dis.offsetsToParseAdded.Remove(address)
}

// executedInstructionInOperand reports an executed start that an earlier
// instruction owns. The start must be released before its hint is parsed.
func (dis *Disasm) executedInstructionInOperand(address uint16) bool {
	if !dis.IsExecutedOpcode(address) {
		return false
	}
	info := dis.mapper.OffsetInfo(address)
	return info != nil && len(info.Data) == 0 && info.IsType(program.CodeOffset)
}

// followsMappingFlow keeps an executed continuation after a possible bank
// change. The execution must refer to the physical bank mapped here.
func (dis *Disasm) followsMappingFlow(address, from uint16) bool {
	return !dis.mappingStops.Contains(from) || dis.IsExecutedOpcode(address)
}

// followsExploredFlow checks direct transfers against the mapped instructions.
// A conditional target outside the explored path is checked after stronger
// code. An unchecked target must not split an instruction for its label.
func (dis *Disasm) followsExploredFlow(address, from uint16, current instruction.Instruction, branch bool) bool {
	if !dis.explorationComplete || current == nil || !branch {
		return true
	}
	if !dis.hasExploredFlow(from) {
		info := dis.mapper.OffsetInfo(address)
		if !current.IsCall() || dis.IsExploredOpcode(address) || dis.IsExecutedOpcode(address) ||
			info.CodeHint == program.CodeOffset {

			return true
		}
		if !dis.speculativeFlow && !dis.needsInferredTarget(address, from) {
			return true
		}
		dis.AddInferredAddressToParse(address, from)

		return false
	}
	if dis.IsExploredOpcode(address) {
		return true
	}
	return dis.followConditionalTarget(address, from, current)
}

func (dis *Disasm) needsInferredTarget(address, from uint16) bool {
	validator, ok := dis.arch.(inferredEntryValidator)
	return ok && !validator.AllowInferredEntry(address, from)
}

// followsInferredTable checks guessed table destinations before they can
// claim instruction bytes. A known table keeps its normal entry rules.
func (dis *Disasm) followsInferredTable(address, from uint16, current instruction.Instruction, branch bool) bool {
	if !dis.speculativeFlow || !branch || current != nil {
		return true
	}
	source := dis.mapper.OffsetInfo(from)
	// A promoted code transfer also has no current instruction.
	if source == nil || source.Code != "" {
		return true
	}
	validator, ok := dis.arch.(speculativeTableValidator)

	return !ok || validator.AllowSpeculativeTableEntry(address)
}

// addUnmappedExplorationEntry requests a bank before address validation can
// permit the static analysis to read the target.
func (dis *Disasm) addUnmappedExplorationEntry(address, from uint16, table bool) {
	if _, mapped := dis.mapper.Resolve(address); !mapped {
		dis.addExplorationEntry(address, from, table)
	}
}

// addExplorationEntry records a branch destination for the mapping explorer
// if the explorer did not reach it. The explorer follows every direct branch
// of the instructions that it decoded, so only destinations of jump tables
// and of instructions that it did not decode are recorded.
func (dis *Disasm) addExplorationEntry(address, from uint16, table bool) {
	if dis.historicalFlow || dis.explored == nil || address < dis.codeBaseAddress || address >= dis.arch.LastCodeAddress() {
		return
	}
	if dis.IsExploredOpcode(address) || !table && dis.hasExploredFlow(from) {
		return
	}
	dis.explorationEntries.Add(explorationEntry{
		address:     address,
		from:        from,
		table:       table,
		speculative: dis.speculativeFlow || !table && !dis.IsExploredOpcode(from) && dis.needsInferredTarget(address, from),
	})
}

// hasExploredFlow excludes entry markers from completed instruction analysis.
// A marker still supplies a boundary for operand protection.
func (dis *Disasm) hasExploredFlow(address uint16) bool {
	physical, mapped := dis.mapper.Resolve(address)
	return mapped && dis.IsExploredOpcode(address) && !dis.entryOnly.Contains(codeKey(physical, address))
}

// unexploredEntries returns the recorded destinations, without destinations
// of instructions that the analysis later changed to data, for example the
// bytes of a jump table after a call.
func (dis *Disasm) unexploredEntries() []explorationDestination {
	addresses := make(map[uint16]explorationDestination)
	for entry := range dis.explorationEntries {
		if !entry.table {
			source := dis.mapper.OffsetInfo(entry.from)
			if source == nil || !source.IsType(program.CodeOffset) || source.IsType(program.CodeAsData) {
				continue
			}
		}

		if _, exists := addresses[entry.address]; !exists || !entry.speculative {
			previous := addresses[entry.address]
			addresses[entry.address] = explorationDestination{
				address:     entry.address,
				speculative: entry.speculative,
				origins:     previous.origins,
			}
		}

		if recorder, ok := dis.arch.(ramInterruptOrigins); ok {
			destination := addresses[entry.address]
			destination.origins = append(destination.origins, recorder.RAMInterruptOrigins(entry.address, entry.from)...)
			addresses[entry.address] = destination
		}
	}

	destinations := make([]explorationDestination, 0, len(addresses))
	for _, address := range slices.Sorted(maps.Keys(addresses)) {
		destination := addresses[address]
		slices.SortFunc(destination.origins, mapper.CompareRAMInterruptOrigins)
		destination.origins = slices.Compact(destination.origins)
		destinations = append(destinations, destination)
	}

	return destinations
}

// isValidCodeAddress checks if an address is within valid code bounds.
func (dis *Disasm) isValidCodeAddress(address uint16) bool {
	// Ignore branching into addresses before the code base address, for example when generating code in
	// zeropage and branching into it to execute it.
	if address < dis.codeBaseAddress || address >= dis.arch.LastCodeAddress() {
		return false
	}

	// For binary mode, also check upper bound (code base + code size)
	if dis.options.Binary && dis.cart != nil {
		codeEnd := dis.codeBaseAddress + uint16(len(dis.cart.PRG))
		if address >= codeEnd {
			return false
		}
	}

	// Don't follow branches to addresses marked as unreachable (dead code)
	if dis.unreachableAddresses.Contains(address) {
		return false
	}

	// An unknown bank register selects the window. The mapping explorer
	// traces the address in each bank that the register can select.
	return dis.mapper.IsMapped(address)
}

// followExecutionFlow parses opcodes and follows the execution flow to parse all code.
func (dis *Disasm) followExecutionFlow(ctx context.Context) error {
	protected := dis.protectedOperands
	speculative := dis.speculativeFlow
	defer func() {
		dis.protectedOperands = protected
		dis.speculativeFlow = speculative
	}()
	for {
		// Check for context cancellation
		select {
		case <-ctx.Done():
			return fmt.Errorf("disassembly cancelled: %w", ctx.Err())
		default:
			// Continue processing
		}

		addr, err := dis.addressToDisassemble()
		if err != nil {
			return err
		}
		if addr == -1 {
			break
		}
		address := uint16(addr)
		dis.splitParsedInstructionAtBranchDestination(address)

		if dis.offsetsParsed.Contains(address) {
			continue
		}
		dis.offsetsParsed.Add(address)

		dis.pc = address
		offsetInfo := dis.mapper.OffsetInfo(dis.pc)
		if offsetInfo.CodeHint == program.DataOffset {
			continue
		}

		inspectCode, err := dis.arch.ProcessOffset(address, offsetInfo)
		if err != nil {
			return fmt.Errorf("error processing offset at address %04x: %w", address, err)
		}
		if !inspectCode {
			continue
		}
		if err := dis.validateInstructionHints(address, offsetInfo); err != nil {
			return err
		}
		dis.reclaimSpeculativeOperands(address, offsetInfo)

		dis.checkInstructionOverlap(address, offsetInfo)

		if dis.arch.HandleDisambiguousInstructions(address, offsetInfo) {
			continue
		}

		dis.changeAddressRangeToCode(address, offsetInfo.Data)
	}

	return nil
}

// in case the current instruction overlaps with an already existing instruction,
// cut the current one short.
func (dis *Disasm) checkInstructionOverlap(address uint16, offsetInfo *offset.DisasmOffset) {
	for i := 1; i < len(offsetInfo.Data) && int(address)+i < int(dis.arch.LastCodeAddress()); i++ {
		followingAddress := address + uint16(i)
		offsetInfoFollowing := dis.mapper.OffsetInfo(followingAddress)

		// Check for regular code overlap or CodeAsData that's a branch destination
		// (CodeAsData that's NOT a branch destination can be consumed by this instruction)
		// An instruction that the emulator did not execute does not own the
		// opcode of an executed instruction.
		isOverlap := offsetInfoFollowing.IsType(program.CodeOffset) ||
			(offsetInfoFollowing.IsType(program.CodeAsData) && dis.isBranchDestination(followingAddress)) ||
			(dis.IsExecutedOpcode(followingAddress) && !dis.IsExecutedOpcode(address))

		if !isOverlap {
			continue
		}

		offsetInfoFollowing.Comment = "branch into instruction detected"
		offsetInfo.Comment = offsetInfo.Code
		offsetInfo.Data = offsetInfo.Data[:i]
		offsetInfo.Code = ""
		offsetInfo.ClearType(program.CodeOffset)
		offsetInfo.SetType(program.CodeAsData | program.DataOffset)

		return
	}
}

func (dis *Disasm) splitParsedInstructionAtBranchDestination(address uint16) {
	if !dis.isBranchDestination(address) {
		return
	}

	target := dis.mapper.OffsetInfo(address)
	if target == nil || len(target.Data) != 0 || !target.IsType(program.CodeOffset) {
		return
	}

	ownerAddress, owner, ok := dis.findInstructionOwner(address)
	if !ok {
		return
	}

	splitIndex := int(address - ownerAddress)
	data := owner.Data

	// A late-discovered entry may start inside bytes already claimed by an
	// earlier trace. Release the suffix so the entry can own and decode it.
	for i := splitIndex; i < len(data); i++ {
		offsetInfo := dis.mapper.OffsetInfo(ownerAddress + uint16(i))
		offsetInfo.Data = nil
		offsetInfo.ClearType(program.CodeOffset)
		dis.offsetsParsed.Remove(ownerAddress + uint16(i))
	}

	owner.Data = data[:splitIndex]
	owner.Comment = owner.Code
	owner.Code = ""
	target.Comment = "branch into instruction detected"
	dis.ChangeAddressRangeToCodeAsData(ownerAddress, owner.Data)
}

func (dis *Disasm) findInstructionOwner(address uint16) (uint16, *offset.DisasmOffset, bool) {
	for candidate := address; candidate > dis.codeBaseAddress; {
		candidate--
		offsetInfo := dis.mapper.OffsetInfo(candidate)
		if offsetInfo == nil {
			return 0, nil, false
		}
		if len(offsetInfo.Data) == 0 {
			continue
		}

		distance := int(address - candidate)
		if offsetInfo.IsType(program.CodeOffset) && len(offsetInfo.Data) > distance {
			return candidate, offsetInfo, true
		}
		return 0, nil, false
	}

	return 0, nil, false
}

// isBranchDestination checks if an address is a branch destination.
func (dis *Disasm) isBranchDestination(address uint16) bool {
	return dis.branchDestinations.Contains(address)
}

// addressToDisassemble returns the next address, or -1 if no work remains.
// Ordinary code, call continuations, and table entries precede inferred entries.
func (dis *Disasm) addressToDisassemble() (int, error) {
	for {
		if len(dis.offsetsToParse) > 0 {
			address := dis.offsetsToParse[0]
			dis.offsetsToParse = dis.offsetsToParse[1:]
			return int(address), nil
		}

		for len(dis.functionReturnsToParse) > 0 {
			address := dis.functionReturnsToParse[0]
			dis.functionReturnsToParse = dis.functionReturnsToParse[1:]

			ok := dis.functionReturnsToParseAdded.Contains(address)
			// if the address was removed from the set it marks the address as not being parsed anymore,
			// this way is more efficient than iterating the slice to delete the element
			if !ok {
				continue
			}
			dis.functionReturnsToParseAdded.Remove(address)

			return int(address), nil
		}

		isEntry, err := dis.jumpEngine.ScanForNewJumpEngineEntry(dis.codeBaseAddress)
		if err != nil {
			return 0, fmt.Errorf("scanning for new jump engine entry: %w", err)
		}
		if !isEntry && !dis.queuePendingCodeEntries() && !dis.promoteInferredEntry() {
			return -1, nil
		}
	}
}

func (dis *Disasm) queuePendingCodeEntries() bool {
	if dis.deferPendingCode || dis.deferInferred && dis.speculativeFlow {
		return false
	}
	pending, ok := dis.arch.(pendingCodeEntries)

	return ok && pending.QueuePendingCodeEntries()
}

func (dis *Disasm) promoteInferredEntry() bool {
	if dis.deferInferred {
		return false
	}
	for len(dis.fallbackEntries) > 0 || len(dis.inferredEntries) > 0 {
		entries := &dis.fallbackEntries
		if len(*entries) == 0 {
			entries = &dis.inferredEntries
		}

		entry := (*entries)[0]
		*entries = (*entries)[1:]
		if entry.seed {
			dis.speculativeFlow = true
			if dis.queueSpeculativeEntry(entry.address) {
				return true
			}

			continue
		}
		if dis.offsetsParsed.Contains(entry.address) || dis.IsProtectedOperand(entry.address) {
			continue
		}
		if _, _, owned := dis.findInstructionOwner(entry.address); owned {
			continue
		}
		source := dis.mapper.OffsetInfo(entry.from)
		if source == nil || source.Code == "" || source.IsType(program.CodeAsData) {
			continue
		}
		if dis.needsInferredTarget(entry.address, entry.from) {
			continue
		}
		dis.protectParsedOperands()
		dis.speculativeFlow = true
		dis.AddAddressToParse(entry.address, entry.address, entry.from, nil, true)

		return true
	}

	return false
}

type inferredEntry struct {
	address, from uint16
	seed          bool
}

type pendingCodeEntries interface {
	QueuePendingCodeEntries() bool
}

type inferredEntryValidator interface {
	AllowInferredEntry(address, from uint16) bool
}

type speculativeTableValidator interface {
	AllowSpeculativeTableEntry(address uint16) bool
}

// explorationEntry is a branch destination and the address of the
// instruction or table entry that refers to it.
type explorationEntry struct {
	address     uint16
	from        uint16
	table       bool
	speculative bool
}

// explorationDestination keeps the strongest known origin of a destination.
type explorationDestination struct {
	address     uint16
	speculative bool
	origins     []mapper.RAMInterruptOrigin
}

type ramInterruptOrigins interface {
	RAMInterruptOrigins(address, from uint16) []mapper.RAMInterruptOrigin
}

func compareFallbackEntries(first, second inferredEntry) int {
	if first.address != second.address {
		return cmp.Compare(first.address, second.address)
	}
	if first.seed != second.seed {
		if first.seed {
			return 1
		}
		return -1
	}

	return cmp.Compare(first.from, second.from)
}

// setOffsetContext sets the function context of an offset. A call begins a
// new context, other branches continue the current context.
func setOffsetContext(offsetInfo *offset.DisasmOffset, address, context uint16, current instruction.Instruction,
	branch bool) {

	if branch && current != nil && current.IsCall() {
		offsetInfo.SetType(program.CallDestination)
		if offsetInfo.Context == 0 {
			offsetInfo.Context = address // begin a new context
		}
	} else if offsetInfo.Context == 0 {
		offsetInfo.Context = context // continue current context
	}
}
