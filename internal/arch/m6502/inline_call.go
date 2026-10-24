package m6502

import (
	"bytes"

	"github.com/retroenv/retrodisasm/internal/mapper"
)

// inlineCallDataSize recognizes a dispatcher that replaces the return
// address with that address plus the size of its inline operands.
func (ar *Arch6502) inlineCallDataSize(start uint16) uint16 {
	var data []byte
	for i := uint16(0); i < 32 && start+i >= start; i++ {
		value, err := ar.dis.ReadMemory(start + i)
		if err != nil {
			break
		}
		data = append(data, value)
	}

	return returnAddressAdvance(data)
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
// addition and two pushes. X or Y keeps the adjusted low byte while the
// high byte receives the carry. Initial zero-page stores can save arguments.
func returnAddressAdvance(data []byte) uint16 {
	for len(data) >= 2 && (data[0] == 0x85 || data[0] == 0x86 || data[0] == 0x84) {
		data = data[2:]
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
