package m6502

import (
	"cmp"
	"unique"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// ramLocation keeps different code images at a shared RAM address separate.
// source identifies the PRG instruction and its function input context.
type ramLocation struct {
	source flowLocation
	pc     uint16
	code   ramValues
}

type ramWork struct {
	location  ramLocation
	registers registers
}

type ramReturn struct {
	source uint16
	code   ramValues
}

func (ex *mappingExplorer) startRAMFlow(loc flowLocation, entry uint16, regs registers) {
	loc.speculative = ex.speculativeCode(loc)
	loc.branch = false
	ex.enqueueRAM(ramLocation{
		source: loc,
		pc:     entry,
		code:   ex.ramCodeValues(loc.state, entry, regs.ram),
	}, regs)
}

func (ex *mappingExplorer) enqueueRAM(loc ramLocation, regs registers) {
	if ex.limited || !ex.currentInputs(loc.source.context) {
		return
	}
	if _, access := ex.mem.RAM(loc.source.state, loc.pc); access != mapper.RAMRead|mapper.RAMWrite {
		return
	}
	if previous, exists := ex.ramSeen[loc]; exists {
		regs = joinRegisters(previous, regs)
		if regs == previous {
			return
		}
	}

	if len(ex.seen)+len(ex.ramSeen) >= mappingLocationLimit {
		ex.retireAnalyses()
		if len(ex.seen)+len(ex.ramSeen) >= mappingLocationLimit {
			ex.limited = true
			return
		}
	}

	if ex.ramSeen == nil {
		ex.ramSeen = make(map[ramLocation]registers)
	}

	ex.ramSeen[loc] = regs
	ex.ramPending = append(ex.ramPending, ramWork{
		location:  loc,
		registers: regs,
	})
}

func (ex *mappingExplorer) retireRAMFlows() {
	for loc := range ex.ramSeen {
		if !ex.currentInputs(loc.source.context) {
			delete(ex.ramSeen, loc)
		}
	}
}

func (ex *mappingExplorer) stepRAM(work ramWork) {
	loc := work.location
	if !ex.currentInputs(loc.source.context) {
		return
	}
	info := ex.readRAMInterruptInstruction(loc.source, loc.pc, work.registers.ram)
	if info.status != ramInterruptComplete || !ramCodeMatches(loc.code, info, work.registers.ram) {
		return
	}
	ins := info.ins
	work = ex.ramControlReads(work, ins)
	if ex.ramControlInputs(work, ins) || ex.ramChangesCode(work, ins) {
		return
	}
	if ex.ramMapperWrite(work, ins) {
		return
	}

	work.registers = ins.apply(ex.mem, work.location.source.state, work.registers)
	if ins.op.Addressing == cpu6502.RelativeAddressing {
		ex.ramBranch(work, ins)
		return
	}
	ex.ramControlInstruction(work, ins)
}

func (ex *mappingExplorer) ramControlInstruction(work ramWork, ins flowInstruction) {
	loc := work.location
	switch ins.op.Instruction.Name {
	case cpu6502.JsrName:
		ex.ramCall(work, ins)

	case cpu6502.JmpName:
		if target, known := ins.jumpTarget(ex.mem, loc.source.state, work.registers); known {
			ex.ramJump(work, target)
		}

	case cpu6502.RtsName:
		ex.followReturn(loc.source, work.registers)

	case cpu6502.BrkName, cpu6502.RtiName, cpu6502.KilName:
		return

	default:
		ex.ramJump(work, loc.pc+uint16(ins.size))
	}
}

func (ex *mappingExplorer) ramBranch(work ramWork, ins flowInstruction) {
	loc := work.location
	next := loc.pc + uint16(ins.size)
	taken, known := ins.branchOutcome(work.registers)
	if !known || taken {
		target := next + uint16(int16(int8(ins.operand)))
		branch := work
		branch.registers.condition = ex.ramBranchCondition(work, target, ins.op.Instruction.Name, true)
		ex.ramJump(branch, target)
	}

	if !known || !taken {
		work.registers.condition = ex.ramBranchCondition(work, next, ins.op.Instruction.Name, false)
		ex.ramJump(work, next)
	}
}

func (ex *mappingExplorer) ramBranchCondition(work ramWork, pc uint16, name string, taken bool) branchCondition {
	if work.location.source.speculative {
		return branchUnknown
	}
	info := ex.readRAMInterruptInstruction(flowLocation{
		context: rootContext,
		state:   work.location.source.state,
	}, pc, work.registers.ram)
	if info.status != ramInterruptComplete || info.ins.op.Addressing != cpu6502.RelativeAddressing {
		return branchUnknown
	}
	if next := info.ins.op.Instruction.Name; next != name && next != complementaryBranches[name] {
		return branchUnknown
	}
	condition := takenBranchConditions[name]
	if !taken {
		condition = condition.opposite()
	}

	return condition
}

func (ex *mappingExplorer) ramJump(work ramWork, target uint16) {
	loc := work.location
	if target < prgStartAddress {
		loc.pc = target
		ex.enqueueRAM(loc, work.registers)
		return
	}
	if ex.allowedTransferTarget(loc.source.state, target, loc.source.speculative) {
		ex.markFlow(loc.source, target, mapper.EntryLocation)
		ex.jump(loc.source, target, work.registers)
	}
}

func (ex *mappingExplorer) ramCall(work ramWork, ins flowInstruction) {
	loc := work.location
	if !ex.allowedTransferTarget(loc.source.state, ins.operand, loc.source.speculative) {
		return
	}
	ex.callTarget.Add(ins.operand)
	ex.markFlow(loc.source, ins.operand, mapper.CallLocation)
	ex.callFrom(ins.operand, returnSite{
		context:   loc.source.context,
		pc:        loc.pc + uint16(ins.size),
		path:      loc.source.path,
		state:     loc.source.state,
		registers: work.registers,
		ram: unique.Make(ramReturn{
			source: loc.source.pc,
			code:   loc.code,
		}),
		speculative: loc.source.speculative,
	})
}

func (ex *mappingExplorer) returnToRAM(site returnSite, exit functionExit, regs registers) {
	resume := site.ram.Value()
	loc := ramLocation{
		source: flowLocation{
			context:     site.context,
			state:       ex.mem.Compose(site.state, exit.state),
			pc:          resume.source,
			path:        cmp.Or(exit.path, site.path),
			speculative: site.speculative || exit.speculative,
		},
		pc:   cmp.Or(exit.continuation, site.pc),
		code: resume.code,
	}
	work := ramWork{
		location:  loc,
		registers: composeRegisters(site.registers, regs),
	}
	if loc.pc >= prgStartAddress {
		ex.ramJump(work, loc.pc)
		return
	}
	ex.enqueueRAM(loc, work.registers)
}
