package disasm

import (
	"slices"

	"github.com/retroenv/retrodisasm/internal/instruction"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/set"
)

func (dis *Disasm) recordSequentialAddress(address uint16, current instruction.Instruction, branch bool) {
	if current == nil || branch {
		return
	}
	if dis.sequentialCode == nil {
		dis.sequentialCode = set.New[uint16]()
	}

	dis.sequentialCode.Add(address)
}

// reclaimSpeculativeOperands gives sequential code priority over an isolated
// speculative seed. Direct references, execution, and annotations keep a seed.
func (dis *Disasm) reclaimSpeculativeOperands(address uint16, source *offset.DisasmOffset) {
	if !dis.sequentialCode.Contains(address) || source == nil || source.Code == "" ||
		source.Opcode == nil || source.Opcode.Instruction().Unofficial() {

		return
	}
	for i := 1; i < len(source.Data); i++ {
		target := address + uint16(i)
		info := dis.mapper.OffsetInfo(target)
		if dis.unreferencedSpeculativeSeed(target, info) {
			dis.releaseSpeculativeInstruction(target, info)
		}
	}
}

func (dis *Disasm) unreferencedSpeculativeSeed(address uint16, info *offset.DisasmOffset) bool {
	if info == nil || info.Code == "" || !info.IsType(program.CodeOffset) ||
		len(info.BranchFrom) != 0 || dis.sequentialCode.Contains(address) {

		return false
	}
	if !slices.Contains(dis.speculative, address) && !slices.Contains(dis.retainedSpeculative, address) {
		return false
	}
	if dis.hasOutgoingBranch(address) {
		return false
	}
	for i := range info.Data {
		at := address + uint16(i)
		if dis.IsExecutedOpcode(at) || seedHasAnnotations(dis.mapper.OffsetInfo(at)) {
			return false
		}
	}

	return true
}

func (dis *Disasm) hasOutgoingBranch(address uint16) bool {
	bank := dis.mapper.MappedBank(address)
	index := dis.mapper.MappedBankIndex(address)
	for target := range dis.branchDestinations {
		info := dis.mapper.OffsetInfo(target)
		if info == nil {
			continue
		}
		for _, ref := range info.BranchFrom {
			// A table reference can remain after its source bytes become code.
			if !ref.Table && ref.ID == bank.ID() && ref.Index == index && ref.Address == address {
				return true
			}
		}
	}

	return false
}

func (dis *Disasm) releaseSpeculativeInstruction(address uint16, info *offset.DisasmOffset) {
	dis.vars.RemoveReferences(address)
	data := info.Data
	for i, value := range data {
		at := address + uint16(i)
		part := dis.mapper.OffsetInfo(at)
		part.Code = ""
		part.Opcode = nil
		part.Data = []byte{value}
		part.ClearType(program.CodeOffset | program.CodeAsData | program.DataOffset | program.CallDestination)
		dis.protectedOperands.Remove(at)
		dis.offsetsParsed.Remove(at)
		dis.offsetsToParseAdded.Remove(at)
	}

	dis.branchDestinations.Remove(address)
}

func seedHasAnnotations(info *offset.DisasmOffset) bool {
	return info.CodeHint != program.UnknownOffset || info.Label != "" || len(info.Aliases) != 0 ||
		info.Comment != "" || info.CommentBefore != "" || info.BlankLines != nil
}
