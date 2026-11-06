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

const (
	// inlineSwitchSteps limits the instructions in all paths of one helper
	// evaluation.
	inlineSwitchSteps = 4096
	// inlineSwitchPaths limits the paths of one helper evaluation.
	inlineSwitchPaths = 256
	// inlineSwitchData limits the size of the inline data after a call.
	inlineSwitchData = 0x100
)

// followInlineSwitch checks a call to a helper that selects its target from
// inline data after the call. The helper pulls the return address into a
// zero-page pointer and does not return to the call. The evaluation follows
// all paths of the helper with the known return address and inline bytes.
// Other RAM values are unknown, so a branch on them continues on both paths.
// Each path must end at an indirect JMP with a known target. Then the inline
// bytes are data, the call has no continuation, and the targets are code.
// The result reports whether the call is such a switch.
func (ar *Arch6502) followInlineSwitch(address uint16, call *offset.DisasmOffset) bool {
	if len(call.Data) != 3 || call.Data[0] != opcodeJsrAbsolute {
		return false
	}
	if ar.inlineSwitchCalls.Contains(address) {
		return true
	}
	mem, ok := ar.mapper.(*mapper.Mapper)
	if !ok {
		return false
	}
	probe := mappingExplorer{
		mem: mem,
	}
	state := mem.Snapshot()
	helper := binary.LittleEndian.Uint16(call.Data[1:])
	if _, _, ok := probe.inlineReaderPrefix(state, helper); !ok {
		return false
	}
	start := address + 3
	result, ok := probe.evaluateInlineSwitch(state, helper, address+2)
	if !ok || result.end > ar.LastCodeAddress() || !ar.canMarkInlineOperands(start, result.end-start) {
		return false
	}

	if ar.inlineSwitchCalls == nil {
		ar.inlineSwitchCalls = set.New[uint16]()
	}

	ar.inlineSwitchCalls.Add(address)
	ar.markInlineSwitchData(start, result.end)
	for _, target := range result.targets {
		ar.dis.AddAddressToParse(target, target, address, nil, true)
	}

	return true
}

// markInlineSwitchData marks the inline bytes of a switch call as data.
func (ar *Arch6502) markInlineSwitchData(start, end uint16) {
	if ar.inlineOperands == nil {
		ar.inlineOperands = set.New[uint16]()
	}

	for at := start; at < end; at++ {
		operand := ar.mapper.OffsetInfo(at)
		operand.SetType(program.DataOffset)
		if len(operand.Data) == 0 && !ar.previousOffsetOwnsByte(at) {
			operand.Data = []byte{ar.mapper.ReadMemory(at)}
		}

		ar.inlineOperands.Add(at)
		ar.dis.MarkAddressAsUnreachable(at)
	}
}

// inlineSwitchPath is one path of a helper evaluation.
type inlineSwitchPath struct {
	pc   uint16
	regs registers
}

// inlineSwitch holds the targets of a helper for one call. end is the first
// address after the inline bytes that the helper reads.
type inlineSwitch struct {
	targets []uint16
	end     uint16
}

// recordRead extends the inline data to a known read after the return
// address.
func (result *inlineSwitch) recordRead(ins flowInstruction, regs registers, ret uint16) {
	if !ins.op.ReadsMemory(cpu6502.MemoryReadInstructions) || ins.op.Addressing == cpu6502.ImmediateAddressing {
		return
	}
	address, known := ins.address(regs)
	if !known || address <= ret || address-ret > inlineSwitchData {
		return
	}

	result.end = max(result.end, address+1)
}

// evaluateInlineSwitch follows all paths of a helper. The stack holds the
// return address of the call.
func (ex *mappingExplorer) evaluateInlineSwitch(state mapper.Snapshot, helper, ret uint16) (inlineSwitch, bool) {
	regs := registers{}
	regs.stack = regs.stack.push(fullyKnown(byte(ret >> 8))).push(fullyKnown(byte(ret)))
	pending := []inlineSwitchPath{{
		pc:   helper,
		regs: regs,
	}}
	result := inlineSwitch{
		end: ret + 1,
	}
	// A path that reaches an earlier state ends. Without this rule, each
	// record with two compared bytes would double the paths.
	seen := set.New[inlineSwitchPath]()
	steps := 0
	paths := 1
	for len(pending) != 0 {
		path := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for done := false; !done && !seen.Contains(path); {
			seen.Add(path)
			steps++
			if steps > inlineSwitchSteps {
				return inlineSwitch{}, false
			}
			ins, ok := readFlowInstruction(ex.mem, state, path.pc)
			if !ok || !ex.inlineSwitchStep(state, ins, path.regs) {
				return inlineSwitch{}, false
			}
			result.recordRead(ins, path.regs, ret)

			var branch inlineSwitchPath
			done, branch, ok = ex.advanceInlineSwitch(state, &path, ins, &result)
			if !ok {
				return inlineSwitch{}, false
			}
			if branch == (inlineSwitchPath{}) {
				continue
			}

			paths++
			if paths > inlineSwitchPaths {
				return inlineSwitch{}, false
			}
			pending = append(pending, branch)
		}
	}

	return result, len(result.targets) != 0
}

// advanceInlineSwitch applies one instruction to a path. It reports whether
// the path ends, a second path for a branch with unknown flags, and whether
// the evaluation can continue.
func (ex *mappingExplorer) advanceInlineSwitch(state mapper.Snapshot, path *inlineSwitchPath, ins flowInstruction,
	result *inlineSwitch) (bool, inlineSwitchPath, bool) {

	next := path.pc + uint16(ins.size)
	switch {
	case ins.op.Instruction.Name == cpu6502.JmpName:
		target, known := ins.jumpTarget(ex.mem, state, path.regs)
		if !known {
			return false, inlineSwitchPath{}, false
		}
		if ins.op.Addressing == cpu6502.AbsoluteAddressing {
			path.pc = target
			return false, inlineSwitchPath{}, true
		}
		// The helper must remove the complete return address.
		if path.regs.stack.depth != 0 || path.regs.stack.unknown {
			return false, inlineSwitchPath{}, false
		}

		if !slices.Contains(result.targets, target) {
			result.targets = append(result.targets, target)
		}

		return true, inlineSwitchPath{}, true

	case ins.op.Addressing == cpu6502.RelativeAddressing:
		taken, known := ins.branchOutcome(path.regs)
		target := ins.branchTarget(next)
		path.pc = next
		if !known {
			return false, inlineSwitchPath{
				pc:   target,
				regs: path.regs,
			}, true
		}

		if taken {
			path.pc = target
		}

		return false, inlineSwitchPath{}, true

	default:
		path.regs = ins.apply(ex.mem, state, path.regs)
		path.pc = next
		return false, inlineSwitchPath{}, true
	}
}

// inlineSwitchStep reports whether the evaluation can apply the instruction.
// A helper cannot call, return, push, or pull more than the return address.
// It can write only to known RAM bytes.
func (ex *mappingExplorer) inlineSwitchStep(state mapper.Snapshot, ins flowInstruction, regs registers) bool {
	name := ins.op.Instruction.Name
	if isUnofficialInstruction(ins.op.Instruction) || name == cpu6502.JsrName || name == cpu6502.KilName ||
		name != cpu6502.JmpName && cpu6502.NotExecutingFollowingOpcodeInstructions.Contains(name) {

		return false
	}

	switch name {
	case cpu6502.PhaName, cpu6502.PhpName, cpu6502.TsxName, cpu6502.TxsName:
		return false
	case cpu6502.PlaName, cpu6502.PlpName:
		return regs.stack.depth != 0 && !regs.stack.unknown
	}

	if !ins.op.WritesMemory(cpu6502.MemoryWriteInstructions) || ins.op.Addressing == cpu6502.AccumulatorAddressing {
		return true
	}
	address, known := ins.address(regs)
	if !known || ex.mem.IsRegister(address) {
		return false
	}
	_, access := memoryRAM(ex.mem, state, address)

	return access&mapper.RAMWrite != 0 && access&mapper.RAMUnknown == 0
}
