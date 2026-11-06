package m6502

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/log"
)

const (
	jumpEngineMaxContextSize = 0x25
)

// checkForJumpEngineExit checks indirect JMP and RTS dispatchers. A table
// supplies the destinations. Some helpers take their operands from the caller.
func (ar *Arch6502) checkForJumpEngineExit(jumpAddress uint16, offsetInfo *offset.DisasmOffset) error {
	instruction := offsetInfo.Opcode.Instruction()
	if instruction.Name() == cpu6502.RtsName {
		ar.followRTSJumpTable(jumpAddress, offsetInfo)
		return nil
	}
	addressing := cpu6502.AddressingMode(offsetInfo.Opcode.Addressing())
	if instruction.Name() != cpu6502.JmpName || addressing != cpu6502.IndirectAddressing {
		return nil
	}
	stackedStart, stackedCall := ar.followStackedIndirectCall(jumpAddress, offsetInfo)
	if stackedCall && !stackedCallKeepsPointer(offsetInfo.Data) {
		return nil
	}
	ar.recordCallbackUse(jumpAddress, offsetInfo)
	if ar.followPreparedSplitTable(jumpAddress, offsetInfo) {
		return nil
	}
	return ar.checkForIndirectJumpEngine(jumpAddress, offsetInfo, stackedStart)
}

func (ar *Arch6502) checkForIndirectJumpEngine(jumpAddress uint16, offsetInfo *offset.DisasmOffset,
	stackedStart uint16) error {

	contextOffsets, contextAddresses := ar.jumpTableContext(jumpAddress, offsetInfo)
	tableOffsets := contextOffsets
	tableAddresses := contextAddresses
	sourceEnd := jumpAddress
	index, found := slices.BinarySearch(contextAddresses, stackedStart)
	if stackedStart != 0 && found {
		// The return-address pushes do not change the table pointer.
		tableOffsets = tableOffsets[:index]
		tableAddresses = tableAddresses[:index]
		sourceEnd = stackedStart
	}

	if ar.followSplitJumpTable(sourceEnd, offsetInfo, tableOffsets, tableAddresses) {
		return nil
	}
	if size := ar.inlineCallDataSize(offsetInfo.Context); size != 0 {
		if err := ar.jumpEngine.HandleInlineCallers(offsetInfo.Context, size, ar.codeBaseAddress); err != nil {
			return fmt.Errorf("handling inline call operands: %w", err)
		}
		return nil
	}
	contextSize := jumpAddress - offsetInfo.Context + 3
	dataReferences, err := ar.jumpEngine.GetContextDataReferences(contextOffsets, contextAddresses, ar.codeBaseAddress)
	if err != nil {
		return fmt.Errorf("getting context data references: %w", err)
	}

	external := false
	if len(dataReferences) > 1 {
		external = ar.jumpEngine.GetFunctionTableReference(offsetInfo.Context, dataReferences)
	}

	inline := ar.inlineDispatcher(offsetInfo.Context, jumpAddress)
	if !inline && !external {
		return nil
	}

	ar.logger.Debug("Jump engine detected",
		log.Hex("address", jumpAddress),
		log.Uint16("code_size", contextSize),
	)

	ar.jumpEngine.AddJumpEngine(offsetInfo.Context, inline)

	if inline {
		if err := ar.jumpEngine.HandleJumpEngineCallers(offsetInfo.Context, ar.codeBaseAddress); err != nil {
			return fmt.Errorf("handling jump engine callers: %w", err)
		}
		return nil
	}
	if contextSize >= jumpEngineMaxContextSize {
		offsetInfo.Comment = "jump engine detected"
	}

	return nil
}

// inlineDispatcher reports whether a short linear helper removes the return
// address before its indirect jump. A helper that jumps to the address after
// its call is not a dispatcher.
func (ar *Arch6502) inlineDispatcher(context, jumpAddress uint16) bool {
	return jumpAddress-context+3 < jumpEngineMaxContextSize && ar.consumesReturnAddress(context, jumpAddress) &&
		!ar.continuesAfterCall(context, jumpAddress)
}

// consumesReturnAddress checks a short linear dispatcher. Two unmatched
// PLA instructions remove the JSR return address. A plain indirect jump
// keeps that address and can return to the instruction after the call.
func (ar *Arch6502) consumesReturnAddress(start, end uint16) bool {
	depth := 0
	for address := start; address < end; {
		info := ar.mapper.OffsetInfo(address)
		if info == nil || info.Opcode == nil || len(info.Data) == 0 || int(address)+len(info.Data) > int(end) {
			return false
		}
		op := info.Opcode
		ins := op.Instruction()
		if ins.IsCall() || op.Addressing() == int(cpu6502.RelativeAddressing) {
			return false
		}
		if _, terminal := cpu6502.NotExecutingFollowingOpcodeInstructions[ins.Name()]; terminal {
			return false
		}
		switch ins.Name() {
		case cpu6502.PhaName, cpu6502.PhpName:
			depth++
		case cpu6502.PlaName:
			depth--

		case cpu6502.PlpName:
			if depth <= 0 {
				return false
			}
			depth--

		case cpu6502.TxsName, cpu6502.KilName:
			return false
		}

		address += uint16(len(info.Data))
	}

	return depth <= -2
}

// checkForJumpEngineCall checks if the current instruction is a call into a jump engine function.
func (ar *Arch6502) checkForJumpEngineCall(address uint16, offsetInfo *offset.DisasmOffset) error {
	instruction := offsetInfo.Opcode.Instruction()
	addressing := cpu6502.AddressingMode(offsetInfo.Opcode.Addressing())
	if instruction.Name() != cpu6502.JsrName || addressing != cpu6502.AbsoluteAddressing {
		return nil
	}

	pc := ar.dis.ProgramCounter()
	_, opcodes, err := ar.ReadOpParam(offsetInfo.Opcode.Addressing(), pc)
	if err != nil {
		return err
	}

	destination := binary.LittleEndian.Uint16(opcodes)
	ar.followCallerSplitTable(address, destination, offsetInfo)
	if err := ar.jumpEngine.HandleJumpEngineDestination(address, destination, ar.codeBaseAddress); err != nil {
		return fmt.Errorf("handling jump engine destination: %w", err)
	}
	return nil
}
