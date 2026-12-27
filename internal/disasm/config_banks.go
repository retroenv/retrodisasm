package disasm

import (
	"fmt"
	"maps"
	"slices"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/set"
)

// prepareConfigBanks checks each annotation and finds the windows that change
// across traces. Mapper writes can select windows that the initial states do not use.
func (dis *Disasm) prepareConfigBanks(traces []mapper.Trace) error {
	if dis.annotations == nil || len(dis.annotations.Banks) == 0 {
		return nil
	}
	mappings := make([]mapper.Mapping, len(traces))
	for i, trace := range traces {
		mappings[i] = dis.mapper.Mapping(trace.State)
		for window, offset := range mappings[i] {
			if offset != mappings[0][window] {
				dis.bankCode.switchable[window] = true
			}
		}
	}

	for _, bank := range slices.Sorted(maps.Keys(dis.annotations.Banks)) {
		for _, span := range dis.annotations.Banks[bank].Spans() {
			mapped := slices.ContainsFunc(mappings, func(mapping mapper.Mapping) bool {
				return span.Mapped(func(address uint16) bool {
					return dis.mapper.MappingBank(mapping, address) == bank
				})
			})
			if !mapped {
				return fmt.Errorf("cannot map bank %d at $%04X-$%04X in one trace", bank, span.Start, span.End)
			}
		}
	}

	return nil
}

func (dis *Disasm) mappingCodeHint(mapping mapper.Mapping, address uint16) program.OffsetType {
	switch code, data := dis.annotations.CodeHint(dis.mapper.MappingBank(mapping, address), address); {
	case data:
		return program.DataOffset
	case code:
		return program.CodeOffset
	default:
		return program.UnknownOffset
	}
}

// initializeBankCode records instruction starts in the code ranges of this mapping.
func (dis *Disasm) initializeBankCode() {
	if dis.annotations == nil || len(dis.annotations.Banks) == 0 {
		return
	}

	dis.bankCode.instructions = set.New[uint16]()
	for bank, annotations := range dis.annotations.Banks {
		mapped := func(address uint16) bool {
			return dis.mapper.PRGBank(address) == bank
		}

		for _, rng := range annotations.Code {
			if !rng.Mapped(mapped) {
				continue
			}
			for address := int(rng.Start); address <= int(rng.End); {
				dis.bankCode.instructions.Add(uint16(address))
				address += max(1, cpu6502.Opcodes[dis.mapper.ReadMemory(uint16(address))].Size())
			}
		}
	}
}

// isBankUnknown reports whether annotations name banks and the address is in a
// window where the program can select different banks.
func (dis *Disasm) isBankUnknown(address uint16) bool {
	return dis.bankCode.switchable[address/mapper.MappingWindowSize]
}

// conflictsWithBankCode reports a target that contradicts the code ranges that
// name the mapped bank, when the reference comes from another bank. The target
// is inside an instruction, or the ranges use the bank in a different window.
// The program then selects a different bank before it uses the target.
func (dis *Disasm) conflictsWithBankCode(address, from uint16) bool {
	if !dis.isBankUnknown(address) || dis.bankCode.instructions.Contains(address) {
		return false
	}
	annotations := dis.annotations.Banks[dis.mapper.PRGBank(address)]
	if annotations == nil {
		return false
	}
	// An entry without a source uses zero for the source address.
	size := uint16(dis.mapper.PRGBankSize())
	if address/size == from/size {
		return false
	}

	sameWindow := false
	for _, rng := range annotations.Code {
		if address >= rng.Start && address <= rng.End {
			return true
		}
		sameWindow = sameWindow || rng.Start/size == address/size
	}

	return len(annotations.Code) != 0 && !sameWindow
}

// pruneMergedSymbols removes the names that only the code of a mapping used
// and that the merged program does not contain.
func (dis *Disasm) pruneMergedSymbols(app *program.Program) {
	if dis.annotations != nil && len(dis.annotations.Banks) != 0 {
		dis.pruneUnusedConfigSymbols(app)
	}
}
