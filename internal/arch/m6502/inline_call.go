package m6502

import (
	"bytes"
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/set"
)

// inlineCallDataSize recognizes a dispatcher that replaces the return
// address with that address plus the size of its inline operands.
func (ar *Arch6502) inlineCallDataSize(start uint16) uint16 {
	if start < ar.codeBaseAddress || start >= ar.LastCodeAddress() {
		return 0
	}
	resolver, resolves := ar.mapper.(addressResolver)
	var data []byte
	for i := uint16(0); i < 32 && start+i >= start; i++ {
		address := start + i
		if resolves {
			if _, mapped := resolver.Resolve(address); !mapped {
				break
			}
		}

		value, err := ar.dis.ReadMemory(address)
		if err != nil {
			break
		}
		data = append(data, value)
	}

	size := returnAddressAdvance(data)
	// An inline jump target needs a complete address word.
	if size < 2 {
		return 0
	}

	return size
}

// inlineCallContinuation keeps a helper's inline bytes out of normal and
// speculative code. Explicit code hints and executed starts keep priority.
func (ar *Arch6502) inlineCallContinuation(address uint16, info *offset.DisasmOffset) uint16 {
	start := address + uint16(len(info.Data))
	if len(info.Data) != 3 || !info.Opcode.Instruction().IsCall() {
		return start
	}
	target := binary.LittleEndian.Uint16(info.Data[1:])
	size := ar.inlineCallDataSize(target)
	if size == 0 || int(start)+int(size) > int(ar.LastCodeAddress()) || !ar.canMarkInlineOperands(start, size) {
		return start
	}
	if ar.inlineOperands == nil {
		ar.inlineOperands = set.New[uint16]()
	}

	for i := range size {
		at := start + i
		operand := ar.mapper.OffsetInfo(at)
		operand.SetType(program.DataOffset)
		if len(operand.Data) == 0 && !ar.previousOffsetOwnsByte(at) {
			operand.Data = []byte{ar.mapper.ReadMemory(at)}
		}

		ar.inlineOperands.Add(at)
		ar.dis.MarkAddressAsUnreachable(at)
	}

	return start + size
}

func (ar *Arch6502) canMarkInlineOperands(start, size uint16) bool {
	checker, evidence := ar.dis.(codeEvidence)
	for i := range size {
		at := start + i
		info := ar.mapper.OffsetInfo(at)
		if info == nil || info.CodeHint == program.CodeOffset || info.IsType(program.CodeOffset|program.CodeAsData) ||
			evidence && checker.IsExecutedOpcode(at) {

			return false
		}
	}

	return true
}

func (ex *mappingExplorer) inlineCallDataSize(state mapper.Snapshot, start uint16) uint16 {
	first, ok := ex.mem.ReadSnapshot(state, start)
	if !ok || first != 0x68 && first != 0x85 && first != 0x86 && first != 0x84 {
		return 0
	}
	var data [32]byte
	count := 0
	for i := range uint16(len(data)) {
		if start+i < start {
			break
		}
		value, mapped := ex.mem.ReadSnapshot(state, start+i)
		if !mapped {
			break
		}
		data[i] = value
		count++
	}

	return returnAddressAdvance(data[:count])
}

// returnAddressAdvance matches two return-address pulls followed by an
// addition and two pushes. X or Y keeps the adjusted low byte. The high byte
// receives the carry through ADC or a conditional increment. Initial
// zero-page stores can save arguments.
func returnAddressAdvance(data []byte) uint16 {
	for len(data) >= 2 && (data[0] == 0x85 || data[0] == 0x86 || data[0] == 0x84) {
		data = data[2:]
	}

	if size := registerReturnAddressAdvance(data); size != 0 {
		return size
	}
	if len(data) < 19 {
		return 0
	}
	size := data[10]
	if size != 2 && size != 3 {
		return 0
	}
	transfer := byte(0xa8)
	restore := byte(0x98)
	if data[11] == 0xaa {
		transfer = 0xaa
		restore = 0x8a
	}

	low := data[2]
	high := data[2] + 1
	expected := []byte{
		0x68, 0x85, low, 0x68, 0x85, high,
		0xa5, low, 0x18, 0x69, size, transfer,
		0xa5, high, 0x69, 0, 0x48, restore, 0x48,
	}
	if !bytes.Equal(data[:len(expected)], expected) {
		return 0
	}
	return uint16(size)
}

// registerReturnAddressAdvance checks a return frame whose high byte stays
// in X or Y. A carry branch increments that byte before the two pushes.
func registerReturnAddressAdvance(data []byte) uint16 {
	if len(data) < 20 || data[11] == 0 {
		return 0
	}
	highSave := byte(0xa8)
	lowSave := byte(0xaa)
	highIncrement := byte(0xc8)
	highRestore := byte(0x98)
	lowRestore := byte(0x8a)
	if data[6] == 0xaa {
		highSave = 0xaa
		lowSave = 0xa8
		highIncrement = 0xe8
		highRestore = 0x8a
		lowRestore = 0x98
	}

	pointer := data[2]
	size := data[11]
	expected := []byte{
		0x68, 0x85, pointer, 0x68, 0x85, pointer + 1,
		highSave, 0xa5, pointer, 0x18, 0x69, size, lowSave,
		0x90, 1, highIncrement, highRestore, 0x48, lowRestore, 0x48,
	}
	if !bytes.Equal(data[:len(expected)], expected) {
		return 0
	}

	return uint16(size)
}
