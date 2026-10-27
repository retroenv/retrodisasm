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
		low := table.table.low
		high := table.table.high
		base := int(min(low, high))
		limit := min(base+256, int(cpu6502.InterruptVectorStartAddress))
		if table.indexStep != 0 {
			limit = ex.steppedDispatchLimit(loc, base, limit)
		}

		for offset := uint16(0); !ex.limited && int(max(low, high))+int(offset) < limit; offset += 2 {
			entry, valid := ex.readSplitDispatchEntry(loc.state, low+offset, high+offset)
			if !valid {
				return
			}
			limit = interleavedTargetLimit(low, high, entry.target, limit)
			if int(max(low, high))+int(offset) >= limit {
				return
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
