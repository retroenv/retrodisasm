package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/offset"
)

// registerHelperPrefix is the maximum size of the two stores at the start of
// a helper that receives a word in two registers.
const registerHelperPrefix = 6

// recordRegisterCallbackAssignment checks two immediate loads of different
// registers before a direct call or jump. The first two instructions of the
// target must store both registers to RAM. Then the caller supplies the
// stored word. A program can use this to set the code that an interrupt
// handler continues at. Only an indirect jump through the same RAM bytes in
// this bank view makes the word a code entry.
func (ar *Arch6502) recordRegisterCallbackAssignment(address uint16, transfer *offset.DisasmOffset) {
	if len(transfer.Data) != 3 || transfer.Data[0] != opcodeJmpAbsolute && transfer.Data[0] != opcodeJsrAbsolute {
		return
	}
	_, code, ok := ar.precedingInstructions(address, transfer.Context, []int{2, 2},
		sequenceSameContext|sequenceNoCodeAsData|sequenceNoEntry)
	if !ok {
		return
	}
	first, firstOK := immediateLoadStore(code[0])
	second, secondOK := immediateLoadStore(code[2])
	if !firstOK || !secondOK || first == second {
		return
	}

	target := binary.LittleEndian.Uint16(transfer.Data[1:])
	destinations, ok := registerHelperStores(ar.readHelperPrefix(target), first, second)
	if !ok {
		return
	}
	ar.addLiteralCallbackPair(destinations[0], destinations[1], code[1], code[3], address)
}

// readHelperPrefix reads the first bytes of a helper in the current bank view.
// The result is shorter at the end of the code or before an unmapped address.
func (ar *Arch6502) readHelperPrefix(start uint16) []byte {
	if start < ar.codeBaseAddress || start >= ar.LastCodeAddress() {
		return nil
	}
	resolver, resolves := ar.mapper.(addressResolver)
	data := make([]byte, 0, registerHelperPrefix)
	for i := range uint16(registerHelperPrefix) {
		address := start + i
		if address < start || address >= ar.LastCodeAddress() {
			break
		}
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

	return data
}

// registerHelperStores returns the destinations of two direct stores at the
// start of the code. The stores can occur in either order. Their opcodes are
// the zero-page store opcodes of the two registers. An absolute store of the
// same register is also accepted.
func registerHelperStores(code []byte, first, second byte) ([2]uint16, bool) {
	if firstDestination, secondDestination, ok := consecutiveStores(code, first, second); ok {
		return [2]uint16{firstDestination, secondDestination}, true
	}
	secondDestination, firstDestination, ok := consecutiveStores(code, second, first)

	return [2]uint16{firstDestination, secondDestination}, ok
}

// consecutiveStores returns the destinations of two direct stores with the
// two opcodes, in this order, at the start of the code.
func consecutiveStores(code []byte, first, second byte) (uint16, uint16, bool) {
	firstDestination, next, ok := directStore(code, 0, first)
	if !ok {
		return 0, 0, false
	}
	secondDestination, _, ok := directStore(code, next, second)

	return firstDestination, secondDestination, ok
}

// immediateLoadStore returns the zero-page store opcode of the register that
// an immediate load opcode writes.
func immediateLoadStore(opcode byte) (byte, bool) {
	switch opcode {
	case opcodeLdaImmediate:
		return opcodeStaZeroPage, true
	case opcodeLdxImmediate:
		return opcodeStxZeroPage, true
	case opcodeLdyImmediate:
		return opcodeStyZeroPage, true
	default:
		return 0, false
	}
}
