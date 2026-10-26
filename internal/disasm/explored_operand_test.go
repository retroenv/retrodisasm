package disasm

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestKnownExploredOperandsKeepEvidenceStrength(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0x8d, 0x2d, 7, 0x60})
	for _, test := range []struct {
		name      string
		known     bool
		overlap   bool
		executed  bool
		annotated bool
		alias     bool
		protected bool
	}{
		{name: "known owner", known: true, protected: true},
		{name: "guessed owner"},
		{name: "known overlapping start", known: true, overlap: true},
		{name: "executed overlapping start", known: true, executed: true},
		{name: "annotated overlapping start", known: true, annotated: true},
		{name: "another CPU origin", known: true, alias: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
			dis.explored = set.NewFromSlice([]uint64{codeKey(0xe000, 0xe000)})
			dis.knownExplored = set.New[uint64]()
			dis.speculativeFlow = true
			if test.known {
				origin := uint16(0xe000)
				if test.alias {
					origin = 0xc000
				}
				dis.knownExplored.Add(codeKey(0xe000, origin))
			}
			if test.overlap {
				dis.knownExplored.Add(codeKey(0xe002, 0xe002))
			}
			if test.executed {
				dis.executed = &executedCode{opcodes: set.NewFromSlice([]int{0xe002})}
			}
			if test.annotated {
				dis.mapper.OffsetInfo(0xe002).CodeHint = program.CodeOffset
			}
			assert.Equal(t, test.protected, dis.IsProtectedOperand(0xe002))
		})
	}
}
