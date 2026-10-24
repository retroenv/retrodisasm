package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/offset"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestSpeculativeMaskedRAMBranchesRequireVariableFlags(t *testing.T) {
	for _, branch := range []byte{0xf0, 0xd0, 0x30, 0x10} {
		for _, operation := range []byte{0x29, 0x09, 0x49} {
			for mask := range 256 {
				mem := &mockMapper{
					offsets: make(map[uint16]*offset.DisasmOffset),
				}
				for i, code := range [][]byte{{0xa5, 0x10}, {operation, byte(mask)}, {branch, 0x10}} {
					mem.offsets[0x8000+uint16(i*2)] = &offset.DisasmOffset{
						Offset: program.Offset{
							Code: "parsed",
							Data: code,
							Type: program.CodeOffset,
						},
						Context: 0x8000,
						Opcode: &Opcode{
							op: cpu6502.Opcodes[code[0]],
						},
					}
				}
				ar := &Arch6502{
					mapper: mem,
				}
				want := variableMaskedFlag(operation, byte(mask), branch)
				assert.Equal(t, want, ar.AllowSpeculativeBranch(0x8004),
					"operation %02x mask %02x branch %02x", operation, mask, branch)
			}
		}
	}
}

func variableMaskedFlag(operation, mask, branch byte) bool {
	var seen [2]bool
	for ram := range 256 {
		value := byte(ram)
		switch operation {
		case 0x29:
			value &= mask
		case 0x09:
			value |= mask
		case 0x49:
			value ^= mask
		}
		flag := value == 0
		if branch == 0x30 || branch == 0x10 {
			flag = value&0x80 != 0
		}
		if flag {
			seen[1] = true
		} else {
			seen[0] = true
		}
	}
	return seen[0] && seen[1]
}
