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

func TestConditionalTargetOutsideExploredPath(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xd0, 0x0c, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa9, 2, 0x8d, 0, 0xa0, 0x4c, 0, 0x80})
	cart.PRG[0x4000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$02", physicalProgramOffset(app, 0xe010).Code)
	assert.Equal(t, "rts", physicalProgramOffset(app, 0x4000).Code)
}

func TestConditionalTargetKeepsExploredOperand(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xd0, 1, 0xa9, 0x60, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	app, err := dis.analyzeMappings(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, "lda #$60", physicalProgramOffset(app, 0xe004).Code)
	assert.Empty(t, physicalProgramOffset(app, 0xe005).Code)
	assert.Equal(t, "rts", physicalProgramOffset(app, 0xe006).Code)
}

func TestConditionalTargetFromGuessedCodeStaysUnexplored(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xd0, 0x0c, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa9, 2, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.explorationComplete = true
	dis.knownExplored = set.New[uint64]()
	dis.explored = set.New[uint64]()
	for _, address := range []uint16{0xe000, 0xe002, 0xe004} {
		physical, ok := dis.mapper.Resolve(address)
		assert.True(t, ok)
		dis.explored.Add(codeKey(physical, address))
	}
	assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe000}))
	assert.Empty(t, dis.mapper.OffsetInfo(0xe010).Code)
}

func TestSpeculativeRAMBranchKeepsAlternativePath(t *testing.T) {
	for _, opcode := range []byte{0xa5, 0xa6, 0xa4, 0x24} {
		cart := &cartridge.Cartridge{
			Mapper: 9,
			PRG:    make([]byte, 0x10000),
		}
		cart.PRG[0xe000] = 0x60
		copy(cart.PRG[0xe100:], []byte{opcode, 0x10, 0xd0, 0x0c, 0x60})
		copy(cart.PRG[0xe110:], []byte{0xa9, 2, 0x60})
		copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
		dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
		dis.explorationComplete = true
		dis.knownExplored = set.New[uint64]()
		dis.explored = set.New[uint64]()
		for _, address := range []uint16{0xe100, 0xe102, 0xe104} {
			physical, ok := dis.mapper.Resolve(address)
			assert.True(t, ok)
			dis.explored.Add(codeKey(physical, address))
		}
		assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe100}))
		assert.Equal(t, "lda #$02", dis.mapper.OffsetInfo(0xe110).Code, "opcode %02x", opcode)
	}
}

func TestConditionalTargetUsesPhysicalCodeAtAnotherOrigin(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{0xa9, 0, 0xd0, 0x0c, 0x60})
	copy(cart.PRG[0xe010:], []byte{0xa9, 2, 0x60})
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.explorationComplete = true
	dis.knownExplored = set.New[uint64]()
	dis.explored = set.New[uint64]()
	for _, address := range []uint16{0xe000, 0xe002, 0xe004} {
		physical, ok := dis.mapper.Resolve(address)
		assert.True(t, ok)
		dis.explored.Add(codeKey(physical, address))
	}
	dis.explored.Add(codeKey(0xe010, 0x8010))
	dis.exploredPhysical = set.NewFromSlice([]int{0xe010})
	assert.NoError(t, dis.followSpeculativeCode(t.Context(), []uint16{0xe000}))
	assert.Equal(t, "lda #$02", dis.mapper.OffsetInfo(0xe010).Code)
}

func physicalProgramOffset(app *program.Program, physical int) program.Offset {
	for _, bank := range app.PRG {
		index := physical - bank.ROMOffset
		if index >= 0 && index < len(bank.Offsets) {
			return bank.Offsets[index]
		}
	}
	return program.Offset{}
}
