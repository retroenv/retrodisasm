package m6502

import (
	"cmp"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

// RAMCallbacks returns the RAM pointers that indirect jumps of the analysis
// read, the literal words that the analysis stores in RAM pointers, and the
// targets that the analysis connects itself. RAM is the same in all bank
// views. A store in one view can supply the target of a jump in another
// view. A jump is returned only if the code before it does not write the
// pointer. Only stores in explored code are returned when the exploration
// supplies the entries. A pointer that indirect data accesses also use is a
// shared scratch pointer, and it does not connect separate views.
func (ar *Arch6502) RAMCallbacks() mapper.RAMCallbacks {
	var result mapper.RAMCallbacks
	for pointer := range ar.openCallbackUses {
		if !ar.callbackData.Contains(pointer) {
			result.Uses = append(result.Uses, pointer.ram())
		}
	}

	slices.SortFunc(result.Uses, compareRAMPointers)
	for pointer, targets := range ar.callbackStores {
		if ar.callbackData.Contains(pointer) {
			continue
		}
		for _, target := range targets {
			if !ar.literalStores.Contains(target.from) || !ar.exploredStore(target.from) {
				continue
			}
			result.Stores = append(result.Stores, mapper.RAMCallback{
				Pointer: pointer.ram(),
				Target:  target.address,
				From:    target.from,
			})
		}
	}

	slices.SortFunc(result.Stores, func(a, b mapper.RAMCallback) int {
		return cmp.Or(compareRAMPointers(a.Pointer, b.Pointer), cmp.Compare(a.Target, b.Target),
			cmp.Compare(a.From, b.From))
	})
	for target := range ar.callbackSources {
		result.Connected = append(result.Connected, target.address)
	}

	slices.Sort(result.Connected)
	result.Connected = slices.Compact(result.Connected)

	return result
}

// recordOpenCallbackUse records the pointer of an indirect jump if the
// linear code before the jump does not store a byte of the pointer. A jump
// after such a store reads a local value, for example a table entry.
func (ar *Arch6502) recordOpenCallbackUse(address, context uint16, pointer callbackPointer) {
	code, _ := ar.previousInstructions(address, ar.backwardScanLimit(address, context),
		func(end uint16, info *offset.DisasmOffset) bool {
			return !ar.dis.IsBranchDestination(end) && info.Context == context
		})
	for _, info := range code {
		ins, ok := decodeTableInstruction(info.Data)
		if !ok || !ins.writesRAM() {
			continue
		}
		switch ins.op.Addressing {
		case cpu6502.AbsoluteAddressing, cpu6502.ZeroPageAddressing:
			if physical, ram := ar.callbackRAMAddress(ins.operand); ram &&
				(physical == pointer.low || physical == pointer.high) {

				return
			}
		}
	}

	if ar.openCallbackUses == nil {
		ar.openCallbackUses = set.New[callbackPointer]()
	}

	ar.openCallbackUses.Add(pointer)
}

// exploredStore reports whether the store instruction is code that the
// exploration reached.
func (ar *Arch6502) exploredStore(address uint16) bool {
	info := ar.mapper.OffsetInfo(address)
	if info == nil || !info.IsType(program.CodeOffset) || info.IsType(program.CodeAsData) {
		return false
	}
	if !ar.exploredEntries {
		return true
	}
	checker, known := ar.dis.(codeEvidence)

	return known && checker.IsExploredOpcode(address)
}

// ram returns the pointer in the type that bank views share.
func (pointer callbackPointer) ram() mapper.RAMPointer {
	return mapper.RAMPointer{
		Low:  pointer.low,
		High: pointer.high,
	}
}

func compareRAMPointers(a, b mapper.RAMPointer) int {
	return cmp.Or(cmp.Compare(a.Low, b.Low), cmp.Compare(a.High, b.High))
}
