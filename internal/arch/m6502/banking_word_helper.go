package m6502

import (
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

type ramHelperKind uint8

const (
	bankInputHelper ramHelperKind = 1 << iota
	wordInputHelper
	jumpInputHelper
	stackSaveHelper
)

// helperStoreEvidence collects the stores of a short RAM helper.
// Stores to adjacent bytes and arithmetic identify word helpers.
// A TSX and RAM stores of X or Y identify helpers that save the stack
// pointer and a continuation address.
type helperStoreEvidence struct {
	bank       bool
	indexStore bool
	stackRead  bool
	load       bool // a register load

	written    ramInputs
	word       bool
	arithmetic bool
}

func (evidence *helperStoreEvidence) kind(branched bool) ramHelperKind {
	var kind ramHelperKind
	if evidence.bank && !branched {
		kind |= bankInputHelper
	}

	if evidence.word && evidence.arithmetic {
		kind |= wordInputHelper
	}

	if evidence.indexStore && evidence.stackRead {
		kind |= stackSaveHelper
	}

	return kind
}

func (evidence *helperStoreEvidence) observe(mem *mapper.Mapper, state mapper.Snapshot, ins flowInstruction) {
	switch ins.op.Instruction.Name {
	case cpu6502.AdcName, cpu6502.SbcName, cpu6502.IncName, cpu6502.DecName:
		evidence.arithmetic = true

	case cpu6502.TsxName:
		evidence.stackRead = true

	case cpu6502.LdaName, cpu6502.LdxName, cpu6502.LdyName:
		evidence.load = true
	}

	if !ins.writesRAM() {
		return
	}
	evidence.bank = evidence.bank || mem.IsRegister(ins.operand)
	address, access := mem.RAM(state, ins.operand)
	if access&mapper.RAMWrite == 0 {
		return
	}

	evidence.observeWrite(address, ins)
}

// observeWrite records a RAM store. A store next to an earlier store
// identifies a word helper.
func (evidence *helperStoreEvidence) observeWrite(address uint16, ins flowInstruction) {
	previous := samePagePrevious(address)
	next := samePageNext(address)
	evidence.word = evidence.word || evidence.written.contains(previous) || evidence.written.contains(next)
	if address > 0 {
		evidence.word = evidence.word || evidence.written.contains(address-1)
	}

	if address+1 < ramAddressCount {
		evidence.word = evidence.word || evidence.written.contains(address+1)
	}

	evidence.written.add(address)
	switch ins.op.Instruction.Name {
	case cpu6502.StxName, cpu6502.StyName:
		evidence.indexStore = true
	}
}
