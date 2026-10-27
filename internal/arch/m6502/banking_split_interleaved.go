package m6502

import (
	"iter"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// followInterleavedDispatch scans aligned words until an invalid entry or
// a target bounds the table. An eight-bit index can read at most 128 words.
func (ex *mappingExplorer) followInterleavedDispatch(loc, next flowLocation, regs registers, jump flowInstruction,
	table splitDispatch, index knownByte) {

	if index.mask&1 == 0 || index.value&1 != 0 {
		return
	}
	loc.speculative = true
	next.speculative = true
	for offset, entry := range ex.interleavedDispatchEntries(loc, table) {
		if offset&index.mask != index.value || !ex.plausibleCode(loc.state, entry.target) {
			continue
		}
		values := table.registers(regs, offset, entry)
		ex.followJumpTarget(loc, next, values, jump, entry.target)
	}
}

func (ex *mappingExplorer) interleavedDispatchEntries(loc flowLocation,
	table splitDispatch) iter.Seq2[byte, splitDispatchEntry] {

	return func(yield func(byte, splitDispatchEntry) bool) {
		base := int(min(table.table.low, table.table.high))
		limit := min(base+256, int(cpu6502.InterruptVectorStartAddress))
		if table.indexStep != 0 {
			limit = ex.steppedDispatchLimit(loc, base, limit)
		}

		for offset := uint16(0); !ex.limited && int(max(table.table.low, table.table.high))+int(offset) < limit; offset += 2 {
			low, lowOK := ex.mem.ReadSnapshot(loc.state, table.table.low+offset)
			high, highOK := ex.mem.ReadSnapshot(loc.state, table.table.high+offset)
			target := uint16(low) | uint16(high)<<8
			if !lowOK || !highOK || !ex.isExecutable(target) {
				return
			}
			if int(target) >= base {
				limit = min(limit, int(target))
				if int(max(table.table.low, table.table.high))+int(offset) >= limit {
					return
				}
			}

			entry := splitDispatchEntry{
				target: target,
				low:    low,
				high:   high,
			}
			if !yield(byte(offset), entry) {
				return
			}
		}
	}
}

func (ex *mappingExplorer) steppedDispatchLimit(loc flowLocation, base, limit int) int {
	for address := base; address < limit; address++ {
		if ex.hasSplitDispatchInstruction(loc, uint16(address)) {
			return address
		}
	}

	return limit
}

func splitDispatchTable(code []byte, pointer uint16) (splitDispatch, bool) {
	low, high, step, ok := steppedPointerTableSources(code, pointer)
	if !ok {
		return splitDispatch{}, false
	}
	if max(low, high)-min(low, high) == 1 {
		return splitDispatch{
			table: splitJumpTable{
				low:   low,
				high:  high,
				count: 128,
			},
			interleaved: true,
			indexStep:   step,
		}, true
	}
	table, valid := splitTableRanges(low, high)

	return splitDispatch{
		table: table,
	}, valid
}
