package m6502

import (
	"encoding/binary"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

// AllowInferredEntry requires code evidence for an unofficial opcode and
// excludes pointer bytes also used for indirect data access. A shared scratch
// pointer does not connect assignments in separate contexts.
func (ar *Arch6502) AllowInferredEntry(address, from uint16) bool {
	if !ar.allowInferredOpcode(address, from) || !ar.plausibleInferredTransfer(address) || ar.inferredInlineData(address, from) {
		return false
	}
	pointers, found := ar.callbackSources[callbackTarget{
		address: address,
		from:    from,
	}]
	if !found {
		return true
	}
	for _, pointer := range pointers {
		if !ar.callbackData.Contains(pointer) {
			return true
		}
	}

	return false
}

func (ar *Arch6502) allowInferredOpcode(address, from uint16) bool {
	value := ar.mapper.ReadMemory(address)
	ins := cpu6502.Opcodes[value].Instruction
	if ins == nil || !ins.Unofficial && ins.Name != cpu6502.KilName {
		return true
	}
	if ar.mapper.OffsetInfo(address).CodeHint == program.CodeOffset || ar.isEvidencedOpcode(address) {
		return true
	}
	source := ar.mapper.OffsetInfo(from)
	if !ar.directTransferInMappedBank(source, from, address) {
		return false
	}
	if value != erasedROMByte || !ar.looksErasedTail(address) {
		return true
	}

	return source.CodeHint == program.CodeOffset || ar.isEvidencedOpcode(from)
}

// directTransferInMappedBank excludes proof across a possible bank change.
func (ar *Arch6502) directTransferInMappedBank(source *offset.DisasmOffset, from, target uint16) bool {
	return directTransferTarget(source, from, target) && !ar.CallMaySelectOtherBank(from, target)
}

func (ar *Arch6502) recordCallbackDataUse(info *offset.DisasmOffset) {
	if len(info.Data) != 2 || info.Opcode.Addressing() != int(cpu6502.IndirectYAddressing) {
		return
	}
	low, lowRAM := ar.callbackRAMAddress(uint16(info.Data[1]))
	high, highRAM := ar.callbackRAMAddress(uint16(info.Data[1] + 1))
	if !lowRAM || !highRAM {
		return
	}
	if ar.callbackData == nil {
		ar.callbackData = set.New[callbackPointer]()
	}

	ar.callbackData.Add(callbackPointer{
		low:  low,
		high: high,
	})
}

func (ar *Arch6502) recordCallbackUse(address uint16, jump *offset.DisasmOffset) {
	if len(jump.Data) != 3 {
		return
	}
	if ar.exploredEntries {
		checker, known := ar.dis.(codeEvidence)
		if !known || !checker.IsExploredOpcode(address) {
			return
		}
	}

	if pointer, ok := ar.jumpPointerRAM(binary.LittleEndian.Uint16(jump.Data[1:])); ok {
		ar.useCallbackPointer(pointer)
		ar.recordOpenCallbackUse(address, jump.Context, pointer)
	}
}

func (ar *Arch6502) useCallbackPointer(pointer callbackPointer) {
	if ar.callbackUses == nil {
		ar.callbackUses = set.New[callbackPointer]()
	}

	if ar.callbackUses.Contains(pointer) {
		return
	}
	ar.callbackUses.Add(pointer)
	for _, target := range ar.callbackStores[pointer] {
		ar.queueCallbackTarget(pointer, target)
	}
}

// recordCallbackAssignment checks adjacent load/store pairs that supply a
// literal value or ROM table bytes. The instructions must be complete and in
// the current context. A direct call or jump can also supply a literal word
// in two registers to a helper that stores them.
// A matching indirect use can be parsed before or after the assignment.
func (ar *Arch6502) recordCallbackAssignment(address uint16, store *offset.DisasmOffset) {
	if len(store.Data) < 2 || store.IsType(program.CodeAsData) {
		return
	}
	if !literalStoreOpcode(store.Data[0]) {
		ar.recordRegisterCallbackAssignment(address, store)
		return
	}
	ar.recordRAMInterruptJump(address, store)
	ar.recordCallbackTableAssignment(address, store)
	ar.recordParallelCallbackAssignment(address, store)
	for _, firstStoreSize := range []int{2, 3} {
		_, code, ok := ar.precedingInstructions(address, store.Context, []int{2, firstStoreSize, 2},
			sequenceNoCodeAsData)
		if !ok {
			continue
		}
		code = append(code, store.Data...)
		first, value1, rest, ok := literalStore(code)
		if !ok {
			continue
		}
		second, value2, rest, ok := literalStore(rest)
		if !ok || len(rest) != 0 {
			continue
		}
		ar.addLiteralCallbackPair(first, second, value1, value2, address)
	}
}

// addLiteralCallbackPair records the stored word for both byte orders.
func (ar *Arch6502) addLiteralCallbackPair(first, second uint16, value1, value2 byte, from uint16) {
	pointer, ok := ar.callbackRAMPointer(first, second)
	if !ok {
		return
	}
	if ar.literalStores == nil {
		ar.literalStores = set.New[uint16]()
	}

	ar.literalStores.Add(from)
	ar.addCallbackStore(pointer, uint16(value1)|uint16(value2)<<8, from)
	ar.addCallbackStore(pointer.reversed(), uint16(value2)|uint16(value1)<<8, from)
}

// precedingInstructions reads complete decoded instructions that end at end.
// sizes holds the size of each instruction in program order. The result is
// the start address and the instruction bytes.
func (ar *Arch6502) precedingInstructions(end, context uint16, sizes []int, rules sequenceRule) (uint16, []byte, bool) {
	total := 0
	for _, size := range sizes {
		total += size
	}

	if int(end) < int(ar.sequenceLowerBound(context, rules))+total {
		return 0, nil, false
	}

	start := end - uint16(total)
	address := start
	var code []byte
	for _, size := range sizes {
		info, valid := ar.sequenceInstruction(address, context, size, rules)
		if !valid || address != start && ar.sequenceEntry(address, context, rules) {
			return 0, nil, false
		}

		code = append(code, info.Data...)
		address += uint16(size)
	}

	if ar.sequenceEntry(end, context, rules) {
		return 0, nil, false
	}

	return start, code, true
}

// sequenceLowerBound returns the lowest start address of a sequence. Without
// the sequenceNoEntry rule, a sequence cannot start before its context entry.
func (ar *Arch6502) sequenceLowerBound(context uint16, rules sequenceRule) uint16 {
	if rules&sequenceNoEntry != 0 {
		return ar.codeBaseAddress
	}

	return max(ar.codeBaseAddress, context)
}

// sequenceInstruction returns the decoded instruction at the address if it
// has the size and passes the checks of the rules.
func (ar *Arch6502) sequenceInstruction(address, context uint16, size int,
	rules sequenceRule) (*offset.DisasmOffset, bool) {

	info := ar.mapper.OffsetInfo(address)
	if info == nil || info.Opcode == nil || len(info.Data) != size ||
		rules&sequenceSameContext != 0 && info.Context != context ||
		rules&sequenceNoCodeAsData != 0 && info.IsType(program.CodeAsData) {

		return nil, false
	}

	return info, true
}

// sequenceEntry reports whether control flow can enter a sequence at the
// address, after its first instruction. Only the sequenceNoEntry rule checks
// this.
func (ar *Arch6502) sequenceEntry(address, context uint16, rules sequenceRule) bool {
	return rules&sequenceNoEntry != 0 && (address == context || ar.dis.IsBranchDestination(address))
}

func (ar *Arch6502) callbackRAMAddress(address uint16) (uint16, bool) {
	mem, ok := ar.mapper.(callbackRAM)
	if !ok {
		return 0, false
	}
	if registers, ok := ar.mapper.(registerChecker); ok && registers.IsRegister(address) {
		return 0, false
	}
	physical, access := mem.RAM(mem.Snapshot(), address)

	return physical, access == mapper.RAMRead|mapper.RAMWrite
}

// callbackRAMPointer resolves two pointer bytes to separate writable RAM bytes.
func (ar *Arch6502) callbackRAMPointer(low, high uint16) (callbackPointer, bool) {
	lowRAM, lowOK := ar.callbackRAMAddress(low)
	highRAM, highOK := ar.callbackRAMAddress(high)
	pointer := callbackPointer{
		low:  lowRAM,
		high: highRAM,
	}

	return pointer, lowOK && highOK && lowRAM != highRAM
}

// jumpPointerRAM resolves the two pointer bytes that an indirect JMP reads.
func (ar *Arch6502) jumpPointerRAM(pointer uint16) (callbackPointer, bool) {
	return ar.callbackRAMPointer(pointer, samePageNext(pointer))
}

func (ar *Arch6502) addCallbackStore(pointer callbackPointer, address, from uint16) {
	if address < ar.codeBaseAddress || address >= ar.LastCodeAddress() {
		return
	}
	target := callbackTarget{
		address: address,
		from:    from,
	}
	if slices.Contains(ar.callbackStores[pointer], target) {
		return
	}
	if ar.callbackStores == nil {
		ar.callbackStores = make(map[callbackPointer][]callbackTarget)
	}

	ar.callbackStores[pointer] = append(ar.callbackStores[pointer], target)
	if ar.callbackUses.Contains(pointer) {
		ar.queueCallbackTarget(pointer, target)
	}
}

func (ar *Arch6502) queueCallbackTarget(pointer callbackPointer, target callbackTarget) {
	if ar.callbackSources == nil {
		ar.callbackSources = make(map[callbackTarget][]callbackPointer)
	}

	if !slices.Contains(ar.callbackSources[target], pointer) {
		ar.callbackSources[target] = append(ar.callbackSources[target], pointer)
	}

	ar.dis.AddInferredAddressToParse(target.address, target.from)
}

// sequenceRule selects the checks for each instruction of a fixed sequence.
type sequenceRule uint8

const (
	// sequenceSameContext requires the code context of the sequence end.
	sequenceSameContext sequenceRule = 1 << iota
	// sequenceNoCodeAsData rejects instructions that are output as data.
	sequenceNoCodeAsData
	// sequenceNoEntry rejects a context entry or branch destination after the
	// first instruction, also at the end address. The sequence can then start
	// before the context entry, for example in code that a jump reaches.
	sequenceNoEntry
)

type callbackRAM interface {
	RAM(state mapper.Snapshot, address uint16) (uint16, mapper.RAMAccess)
	Snapshot() mapper.Snapshot
}

// callbackPointer identifies the physical RAM bytes read by an indirect JMP.
// Each bank view keeps its own assignments and uses.
type callbackPointer struct {
	low, high uint16
}

type callbackTarget struct {
	address, from uint16
}

// reversed returns the pointer with its two bytes swapped.
func (ptr callbackPointer) reversed() callbackPointer {
	return callbackPointer{
		low:  ptr.high,
		high: ptr.low,
	}
}

// literalStore returns one immediate load and its matching direct store.
// Indexed stores and loads from memory do not supply a literal address byte.
func literalStore(code []byte) (address uint16, value byte, remaining []byte, ok bool) {
	if len(code) < 4 {
		return 0, 0, nil, false
	}
	var store byte
	switch code[0] {
	case opcodeLdaImmediate:
		store = opcodeStaZeroPage
	case opcodeLdxImmediate:
		store = opcodeStxZeroPage
	case opcodeLdyImmediate:
		store = opcodeStyZeroPage
	default:
		return 0, 0, nil, false
	}

	address, size, ok := directStore(code, 2, store)
	if !ok {
		return 0, 0, nil, false
	}
	return address, code[1], code[size:], true
}

func literalStoreOpcode(opcode byte) bool {
	switch opcode {
	case opcodeStaZeroPage, opcodeStxZeroPage, opcodeStyZeroPage,
		opcodeStaAbsolute, opcodeStxAbsolute, opcodeStyAbsolute:
		return true
	}

	return false
}
