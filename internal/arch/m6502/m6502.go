// Package m6502 provides a 6502 architecture specific disassembler code.
package m6502

import (
	"context"
	"errors"
	"fmt"

	"github.com/retroenv/retrodisasm/internal/consts"
	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrodisasm/internal/jumpengine"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrodisasm/internal/vars"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/arch/system/nes/parameter"
	"github.com/retroenv/retrogolib/log"
	"github.com/retroenv/retrogolib/set"
)

// Opcodes of the fixed instruction patterns that the table, callback, and
// helper recognizers compare byte by byte.
const (
	opcodeAdcImmediate = 0x69
	opcodeAndImmediate = 0x29
	opcodeBcc          = 0x90
	opcodeBitAbsolute  = 0x2c
	opcodeBitZeroPage  = 0x24
	opcodeClc          = 0x18
	opcodeDex          = 0xca
	opcodeDey          = 0x88
	opcodeEorImmediate = 0x49
	opcodeInx          = 0xe8
	opcodeIny          = 0xc8
	opcodeJmpAbsolute  = 0x4c
	opcodeJmpIndirect  = 0x6c
	opcodeJsrAbsolute  = 0x20
	opcodeLdaAbsolute  = 0xad
	opcodeLdaAbsoluteX = 0xbd
	opcodeLdaAbsoluteY = 0xb9
	opcodeLdaImmediate = 0xa9
	opcodeLdaZeroPage  = 0xa5
	opcodeLdxAbsolute  = 0xae
	opcodeLdxAbsoluteY = 0xbe
	opcodeLdxImmediate = 0xa2
	opcodeLdxZeroPage  = 0xa6
	opcodeLdyAbsolute  = 0xac
	opcodeLdyAbsoluteX = 0xbc
	opcodeLdyImmediate = 0xa0
	opcodeLdyZeroPage  = 0xa4
	opcodeOraImmediate = 0x09
	opcodePha          = 0x48
	opcodePla          = 0x68
	opcodeStaAbsolute  = 0x8d
	opcodeStaZeroPage  = 0x85
	opcodeStxAbsolute  = 0x8e
	opcodeStxZeroPage  = 0x86
	opcodeStyAbsolute  = 0x8c
	opcodeStyZeroPage  = 0x84
	opcodeTax          = 0xaa
	opcodeTay          = 0xa8
	opcodeTxa          = 0x8a
	opcodeTya          = 0x98

	// absoluteStoreOffset is the distance from a zero-page store opcode to
	// the absolute store opcode of the same register.
	absoluteStoreOffset = opcodeStaAbsolute - opcodeStaZeroPage
)

// addressResolver maps a CPU address to its physical ROM offset.
type addressResolver interface {
	// Resolve returns the physical ROM offset of a CPU address.
	Resolve(address uint16) (int, bool)
}

// registerChecker reports whether a CPU address is a mapper register.
type registerChecker interface {
	// IsRegister returns true if the address is a mapper register.
	IsRegister(address uint16) bool
}

// codeEvidence reports known code and operands owned by stronger code.
type codeEvidence interface {
	// IsExecutedOpcode reports whether an emulator executed an instruction
	// at the address.
	IsExecutedOpcode(address uint16) bool
	// IsExploredOpcode reports code reached with the current analysis strength.
	IsExploredOpcode(address uint16) bool
	// IsKnownExploredOpcode reports a start reached without a bank guess.
	IsKnownExploredOpcode(address uint16) bool
	// IsProtectedOperand reports whether stronger code owns this operand byte.
	IsProtectedOperand(address uint16) bool
}

// disasm defines the minimal interface needed from the disassembler.
type disasm interface {
	// AddAddressToParse adds an address to the list to be processed.
	AddAddressToParse(address, context, from uint16, currentInstruction instruction.Instruction, isABranchDestination bool)
	// AddInferredAddressToParse queues a weaker entry after ordinary code.
	AddInferredAddressToParse(address, from uint16)
	// Cart returns the loaded cartridge.
	Cart() *cartridge.Cartridge
	// ChangeAddressRangeToCodeAsData sets a range of code address to code as data types.
	ChangeAddressRangeToCodeAsData(address uint16, data []byte)
	// IsBranchDestination checks if an address is a branch destination.
	IsBranchDestination(address uint16) bool
	// MarkAddressAsUnreachable marks an address as unreachable code.
	MarkAddressAsUnreachable(address uint16)
	// Options returns the disassembler options.
	Options() options.Disassembler
	// ProgramCounter returns the current program counter of the execution tracer.
	ProgramCounter() uint16
	// ReadMemory reads a byte from the memory at the given address.
	ReadMemory(address uint16) (byte, error)
	// ReadMemoryWord reads a word from the memory at the given address.
	ReadMemoryWord(address uint16) (uint16, error)
	// SetCodeBaseAddress sets the code base address.
	SetCodeBaseAddress(address uint16)
	// SetHandlers sets the program vector handlers.
	SetHandlers(handlers program.Handlers)
	// SetVectorsStartAddress sets the start address of the vectors.
	SetVectorsStartAddress(address uint16)
}

// Dependencies contains the dependencies needed by Arch6502.
type Dependencies struct {
	Disasm     disasm
	Mapper     offset.Mapper
	JumpEngine *jumpengine.JumpEngine
	Vars       *vars.Vars
	Consts     *consts.Consts
}

type Arch6502 struct {
	converter                      parameter.Converter
	dis                            disasm
	jumpEngine                     *jumpengine.JumpEngine
	logger                         *log.Logger
	mapper                         offset.Mapper
	vars                           *vars.Vars
	consts                         *consts.Consts
	codeBaseAddress                uint16
	complementaryBranchPairs       []ComplementaryBranchPair
	complementaryBranchSecondAddrs set.Set[uint16]      // addresses of second branches in complementary pairs
	options                        options.Disassembler // Stored options for early access (before dependency injection)

	// exploredEntries is set for the analysis of a bank view. The mapping
	// exploration supplies its entry points, also the interrupt handlers.
	exploredEntries bool

	// The callback fields connect pointer assignments with indirect jumps
	// that use the same physical RAM bytes.
	callbackStores  map[callbackPointer][]callbackTarget
	callbackUses    set.Set[callbackPointer]
	callbackData    set.Set[callbackPointer]
	callbackSources map[callbackTarget][]callbackPointer
	// openCallbackUses holds the pointers of indirect jumps that the code
	// before the jump does not write. literalStores holds the addresses of
	// the stores that supply a literal word.
	openCallbackUses set.Set[callbackPointer]
	literalStores    set.Set[uint16]

	// The RAM interrupt fields keep the RAM prefixes that interrupt vectors
	// run before their indirect jump.
	ramPrograms      []mapper.RAMInterruptProgram
	ramInterruptUses set.Set[callbackPointer]

	tableHelpers   map[callTableKey]callTableHelper
	inlineOperands set.Set[uint16]
	// inlineSwitchCalls keeps the calls of helpers that select a target
	// from inline data and do not return.
	inlineSwitchCalls set.Set[uint16]

	moduleSources        set.Set[uint16]
	pendingModuleVectors []moduleVector
}

// New returns a new 6502 architecture configuration.
func New(logger *log.Logger, converter parameter.Converter) *Arch6502 {
	return &Arch6502{
		converter:                      converter,
		logger:                         logger,
		complementaryBranchSecondAddrs: set.New[uint16](),
	}
}

// NewTrace creates an independent analysis of a bank view with the same
// architecture settings.
func (ar *Arch6502) NewTrace() *Arch6502 {
	next := New(ar.logger, ar.converter)
	next.options = ar.options
	next.exploredEntries = true

	return next
}

// InjectDependencies sets the required dependencies for this architecture.
func (ar *Arch6502) InjectDependencies(deps Dependencies) {
	ar.dis = deps.Disasm
	ar.mapper = deps.Mapper
	ar.jumpEngine = deps.JumpEngine
	ar.vars = deps.Vars
	ar.consts = deps.Consts
}

// SetOptions sets disassembler options before dependency injection.
// This is needed because BankWindowSize is called before InjectDependencies.
func (ar *Arch6502) SetOptions(opts options.Disassembler) {
	ar.options = opts
}

// SetCodeBaseAddress sets the code base address for this architecture.
func (ar *Arch6502) SetCodeBaseAddress(address uint16) {
	ar.codeBaseAddress = address
}

// LastCodeAddress returns the last possible address of code.
// This is used in systems where the last address is reserved for
// the interrupt vector table.
func (ar *Arch6502) LastCodeAddress() uint16 {
	return cpu6502.InterruptVectorStartAddress
}

func (ar *Arch6502) ProcessOffset(address uint16, offsetInfo *offset.DisasmOffset) (bool, error) {
	inspectCode, err := ar.initializeOffsetInfo(offsetInfo)
	if err != nil {
		return false, err
	}
	if !inspectCode {
		return false, nil
	}

	op := offsetInfo.Opcode
	instruction := op.Instruction()
	name := instruction.Name()
	pc := ar.dis.ProgramCounter()

	if op.Addressing() == int(cpu6502.ImpliedAddressing) {
		offsetInfo.Code = name
	} else {
		params, err := ar.processParamInstruction(pc, offsetInfo)
		if err != nil {
			if errors.Is(err, errInstructionOverlapsIRQHandlers) {
				ar.handleInstructionIRQOverlap(address, offsetInfo)
				return true, nil
			}
			return false, err
		}
		offsetInfo.Code = fmt.Sprintf("%s %s", name, params)
	}

	ar.recordCallbackDataUse(offsetInfo)
	ar.recordCallbackAssignment(pc, offsetInfo)
	ar.recordModuleVectors(pc, offsetInfo)

	ar.recordComplementaryBranch(pc, offsetInfo, name)

	// Check if this is the second instruction of a complementary branch pair
	// If so, don't add the following address to parse (it's unreachable code)
	isSecondComplementaryBranch := ar.complementaryBranchSecondAddrs.Contains(pc)

	// KIL halts the CPU. Older dependency metadata omits it from this set.
	if _, ok := cpu6502.NotExecutingFollowingOpcodeInstructions[name]; ok || name == cpu6502.KilName {
		if err := ar.checkForJumpEngineExit(pc, offsetInfo); err != nil {
			return false, err
		}
	} else if !isSecondComplementaryBranch {
		// Only add following address if this is not a second complementary branch.
		// A call to an inline switch helper does not return.
		if !ar.followInlineSwitch(pc, offsetInfo) {
			followingOpcodeAddress := ar.inlineCallContinuation(pc, offsetInfo)
			ar.dis.AddAddressToParse(followingOpcodeAddress, offsetInfo.Context, address, instruction, false)
		}

		if err := ar.checkForJumpEngineCall(pc, offsetInfo); err != nil {
			return false, err
		}
	}

	// Follow CPU control flow using the full encoding before splitting output
	// records at physical storage boundaries.
	ar.truncateInstructionAtMappedBankBoundary(address, offsetInfo)

	return true, nil
}

// PostProcessCode performs architecture-specific post-processing after all code is disassembled.
func (ar *Arch6502) PostProcessCode() error {
	ar.ProcessComplementaryBranches()
	return nil
}

// BankWindowSize returns the bank window size.
// Returns 0 for binary mode to use single-bank mode (no bank windowing).
func (ar *Arch6502) BankWindowSize(_ *cartridge.Cartridge) int {
	// Debug: check if options.Binary is set
	if ar.options.Binary {
		return 0 // Single-bank mode for binary files
	}
	return 0x2000 // Multi-bank mode for NES ROMs
}

// ExploreMappings follows register writes on direct control-flow paths from
// the power-on state. The interrupt handlers start in the state that the
// program sets up. Mapping combinations are discovered on demand. The result
// groups the explored code by bank view.
func (ar *Arch6502) ExploreMappings(ctx context.Context, mem *mapper.Mapper,
	hints mapper.ExplorationHints) (mapper.Exploration, error) {

	ex, err := ar.explore(ctx, mem, hints)
	if err != nil {
		return mapper.Exploration{}, err
	}
	return ex.results(), nil
}

func (ar *Arch6502) explore(ctx context.Context, mem *mapper.Mapper,
	hints mapper.ExplorationHints) (*mappingExplorer, error) {

	ex := newMappingExplorer(mem, hints, ar.options.StopAtUnofficial)

	start := mem.PowerOn()
	ex.trace(start)

	// Hints can mark code that no followed write selects. The seeds map each
	// bank, so that the hinted code of every bank is explored.
	if ex.hasHints() {
		for state := range mem.Seeds() {
			ex.trace(state)
		}
	}

	for _, state := range mem.ResolveState(start, cpu6502.InterruptVectorStartAddress) {
		ex.seedVectors(state, cpu6502.ResetAddress)
	}

	ex.seedEntries(hints.Entries)

	if err := ex.explore(ctx); err != nil {
		return nil, err
	}
	if err := ex.exploreInterrupts(ctx); err != nil {
		return nil, err
	}
	// The emulated code starts are only marked, so that the analysis of their
	// views follows them. The exploration does not follow them: their
	// registers are unknown, and bank guesses would add false entries. The
	// emulator records a start at each transfer to another window, so the
	// views reach the executed code without the exploration.
	for _, entry := range ex.unexplored(hints.Emulated) {
		ex.mark(entry.State, entry.Address, mapper.HintLocation)
	}

	return ex, nil
}

func (ar *Arch6502) truncateInstructionAtMappedBankBoundary(address uint16, offsetInfo *offset.DisasmOffset) {
	ownedBytes := ar.instructionBytesInMappedBank(address, len(offsetInfo.Data))
	if ownedBytes == len(offsetInfo.Data) {
		return
	}

	// A CPU instruction may cross from a switchable window into a fixed bank,
	// but its bytes are not contiguous in the cartridge image.
	offsetInfo.Data = offsetInfo.Data[:ownedBytes]
	offsetInfo.SetType(program.CodeAsData)
	ar.dis.ChangeAddressRangeToCodeAsData(address, offsetInfo.Data)
}

func (ar *Arch6502) instructionBytesInMappedBank(address uint16, length int) int {
	startBank := ar.mapper.MappedBank(address)
	resolver, hasResolver := ar.mapper.(addressResolver)
	var physicalStart int
	if hasResolver {
		physicalStart, _ = resolver.Resolve(address)
	}

	for i := 1; i < length; i++ {
		if ar.mapper.MappedBank(address+uint16(i)).ID() != startBank.ID() {
			return i
		}
		if hasResolver {
			physical, ok := resolver.Resolve(address + uint16(i))
			if !ok || physical != physicalStart+i {
				return i
			}
		}
	}

	return length
}

// recordComplementaryBranch records complementary branch sequences (BNE+BEQ, etc.)
// that create unconditional branches. The pair is post-processed after all branch
// destinations are known.
func (ar *Arch6502) recordComplementaryBranch(pc uint16, offsetInfo *offset.DisasmOffset, name string) {
	if !ar.DetectComplementaryBranchSequence(pc, offsetInfo) {
		return
	}

	nextAddress := pc + uint16(len(offsetInfo.Data))
	nextByte, _ := ar.dis.ReadMemory(nextAddress)
	nextOpcode := cpu6502.Opcodes[nextByte]

	ar.complementaryBranchPairs = append(ar.complementaryBranchPairs, ComplementaryBranchPair{
		FirstAddress:  pc,
		SecondAddress: nextAddress,
		FirstBranch:   name,
		SecondBranch:  nextOpcode.Instruction.Name,
	})
	// Track the second branch address so we don't continue parsing past it
	ar.complementaryBranchSecondAddrs.Add(nextAddress)
}

// isEvidencedOpcode reports an instruction start that the emulator executed
// or that the exploration reached with the current analysis strength.
func (ar *Arch6502) isEvidencedOpcode(address uint16) bool {
	checker, ok := ar.dis.(codeEvidence)
	return ok && (checker.IsExecutedOpcode(address) || checker.IsExploredOpcode(address))
}

// relativeBranchTarget returns the target of a relative branch at address.
func relativeBranchTarget(address uint16, offset byte) uint16 {
	return address + 2 + uint16(int8(offset))
}
