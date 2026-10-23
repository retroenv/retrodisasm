package m6502

import (
	"encoding/binary"

	"github.com/retroenv/retrodisasm/internal/offset"
)

func (ar *Arch6502) followRTSJumpTable(address uint16, ret *offset.DisasmOffset) {
	if int(address) < int(max(ar.codeBaseAddress, ret.Context))+8 {
		return
	}
	previous := address - 8
	var code []byte
	// Check four complete instructions directly before RTS.
	for _, size := range []int{3, 1, 3, 1} {
		info := ar.mapper.OffsetInfo(previous)
		if info == nil || info.Opcode == nil || len(info.Data) != size {
			return
		}
		code = append(code, info.Data...)
		previous += uint16(size)
	}
	table, ok := rtsTableSources(code)
	if !ok || min(table.low, table.high) < ar.codeBaseAddress {
		return
	}
	ar.followRTSTableEntries(table)
}

func (ar *Arch6502) followRTSTableEntries(table rtsJumpTable) {
	limit := int(ar.LastCodeAddress())
	for i := range table.count {
		low, high := int(table.low)+i*table.stride, int(table.high)+i*table.stride
		if max(low, high) >= limit || !ar.isTableByte(uint16(low)) || !ar.isTableByte(uint16(high)) {
			return
		}
		lo, err := ar.dis.ReadMemory(uint16(low))
		if err != nil {
			return
		}
		hi, err := ar.dis.ReadMemory(uint16(high))
		if err != nil {
			return
		}
		target := (uint16(lo) | uint16(hi)<<8) + 1
		if target < ar.codeBaseAddress || target >= ar.LastCodeAddress() {
			return
		}
		limit = table.targetLimit(target, limit)
		if max(low, high) >= limit {
			return
		}
		ar.dis.AddAddressToParse(target, target, uint16(low), nil, true)
	}
}

// rtsJumpTable holds addresses minus one. The high byte is pushed first.
// Separate arrays have a fixed count. Interleaved words have at most 128
// entries because the CPU index has eight bits.
type rtsJumpTable struct {
	low, high     uint16
	count, stride int
}

// targetLimit keeps targets outside the table bytes. A target after an
// interleaved table bounds its size when no explicit count is available.
func (tb rtsJumpTable) targetLimit(target uint16, limit int) int {
	base := int(min(tb.low, tb.high))
	if tb.stride == 2 {
		if int(target) >= base {
			return min(limit, int(target))
		}
		return limit
	}
	if int(target) >= base && int(target) < base+2*tb.count {
		return 0
	}
	return limit
}

// rtsTableSources matches two indexed loads, each followed by PHA. Both
// loads must use the same index. RTS adds one to the assembled address.
func rtsTableSources(code []byte) (rtsJumpTable, bool) {
	if len(code) != 8 || code[0] != 0xbd && code[0] != 0xb9 ||
		code[4] != code[0] || code[3] != 0x48 || code[7] != 0x48 {

		return rtsJumpTable{}, false
	}
	high := binary.LittleEndian.Uint16(code[1:3])
	low := binary.LittleEndian.Uint16(code[5:7])
	count := int(max(low, high) - min(low, high))
	if count == 0 || count > 256 {
		return rtsJumpTable{}, false
	}
	table := rtsJumpTable{
		low:    low,
		high:   high,
		count:  count,
		stride: 1,
	}
	if count == 1 {
		table.count, table.stride = 128, 2
	}
	return table, true
}
