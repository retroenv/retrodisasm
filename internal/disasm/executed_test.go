package disasm

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrodisasm/internal/assembler"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrodisasm/internal/options"
	"github.com/retroenv/retrodisasm/internal/program"
	"github.com/retroenv/retrogolib/arch"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestExecutedCodeSample(t *testing.T) {
	dis := &Disasm{}
	assert.False(t, dis.HasExecutionHints())
	assert.Empty(t, dis.ExecutedViews())
	assert.Empty(t, dis.ExecutedOperandViews())
	opcodes, operands, frames := dis.ExecutedCode()
	assert.Len(t, opcodes, 0)
	assert.Len(t, operands, 0)
	assert.Equal(t, uint64(0), frames)
	dis.executed = &executedCode{
		opcodes:  set.NewFromSlice([]int{3, 0}),
		operands: set.NewFromSlice([]int{4, 1}),
		frames:   120,
		views:    []mapper.InstructionLocation{{ROMOffset: 0, Address: 0x8000}},
		operandViews: []mapper.InstructionLocation{
			{
				ROMOffset: 1,
				Address:   0x8001,
			},
		},
	}
	assert.True(t, dis.HasExecutionHints())
	opcodes, operands, frames = dis.ExecutedCode()
	assert.Equal(t, []int{0, 3}, opcodes)
	assert.Equal(t, []int{1, 4}, operands)
	assert.Equal(t, uint64(120), frames)
	views := dis.ExecutedViews()
	assert.Equal(t, []mapper.InstructionLocation{{ROMOffset: 0, Address: 0x8000}}, views)
	views[0].Address = 0xa000
	assert.Equal(t, uint16(0x8000), dis.ExecutedViews()[0].Address)
	operandViews := dis.ExecutedOperandViews()
	assert.Equal(t, uint16(0x8001), operandViews[0].Address)
	operandViews[0].Address = 0xc001
	assert.Equal(t, uint16(0x8001), dis.ExecutedOperandViews()[0].Address)
	opcodes[0] = 99
	operands[0] = 99
	opcodes, operands, _ = dis.ExecutedCode()
	assert.Equal(t, []int{0, 3}, opcodes)
	assert.Equal(t, []int{1, 4}, operands)
}

func TestExecutedOpcodeKeepsCPUAddress(t *testing.T) {
	cart := &cartridge.Cartridge{PRG: make([]byte, 0x4000)}
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.executed = &executedCode{
		opcodes: set.NewFromSlice([]int{4}),
		views:   []mapper.InstructionLocation{{ROMOffset: 4, Address: 0x8004}},
	}
	assert.True(t, dis.IsExecutedOpcode(0x8004))
	assert.False(t, dis.IsExecutedOpcode(0xc004))
	assert.False(t, dis.IsExecutedOpcode(0x8005))
	assert.False(t, dis.IsExecutedOpcode(0x4004))
	// A physical-only sample cannot distinguish the two CPU addresses.
	dis.executed.views = nil
	assert.True(t, dis.IsExecutedOpcode(0xc004))
}

func TestExecutedAliasKeepsOtherViewOperandProtected(t *testing.T) {
	cart := &cartridge.Cartridge{PRG: make([]byte, 0x4000)}
	copy(cart.PRG[3:], []byte{0xa9, 0xea, 0x60})
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.executed = &executedCode{
		opcodes: set.NewFromSlice([]int{4}),
		views:   []mapper.InstructionLocation{{ROMOffset: 4, Address: 0x8004}},
	}
	dis.protectedOperands = set.NewFromSlice([]uint16{0x8004, 0xc004})
	assert.False(t, dis.IsProtectedOperand(0x8004))
	assert.True(t, dis.IsProtectedOperand(0xc004))
}

func TestExecutedOpcodeKeepsPhysicalBank(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cart, nil)
	dis.executed = &executedCode{
		opcodes: set.NewFromSlice([]int{4}),
		views:   []mapper.InstructionLocation{{ROMOffset: 4, Address: 0x8004}},
	}
	for _, bank := range []byte{0, 2} {
		state, handled := dis.mapper.Write(dis.mapper.PowerOn(), 0xa000, bank)
		assert.True(t, handled)
		dis.mapper = dis.mapper.NewTrace(state)
		assert.Equal(t, bank == 0, dis.IsExecutedOpcode(0x8004))
	}
}

func TestExecutedContinuationAfterMappingStop(t *testing.T) {
	for _, executed := range []bool{false, true} {
		t.Run(strconv.FormatBool(executed), func(t *testing.T) {
			// A mapper write can change another window or keep the mapping.
			// The emulator then executes the next instruction in this bank.
			input := []byte{0x8d, 0, 0x80, 0xa9, 0x42, 0x60}
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cartridge.New(), input)
			dis.mappingStops = set.NewFromSlice([]uint16{0x8000})
			if executed {
				dis.executed = &executedCode{
					opcodes:  set.NewFromSlice([]int{0, 3, 5}),
					operands: set.NewFromSlice([]int{1, 2, 4}),
				}
			}
			assert.NoError(t, dis.followCode(t.Context()))
			assert.Equal(t, executed, dis.mapper.OffsetInfo(0x8003).IsType(program.CodeOffset))
			if executed {
				assert.Equal(t, "lda #$42", dis.mapper.OffsetInfo(0x8003).Code)
			}
		})
	}
}

func TestDisasmKeepsExecutedInstructions(t *testing.T) {
	// The emulator executed the code from $8000 to $8006. The branch at
	// $8007 is in code that the program does not run, and its destination
	// is the operand byte of the executed instruction at $8004.
	tests := []struct {
		name   string
		branch []byte
	}{
		{
			name:   "jump",
			branch: []byte{0x4c, 0x05, 0x80}, // jmp $8005
		},
		{
			name:   "relative branch",
			branch: []byte{0x30, 0xfc}, // bmi $8005
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := append([]byte{
				0xa5, 0x00, // $8000: lda $00
				0xf0, 0x03, // $8002: beq $8007
				0xa9, 0x30, // $8004: lda #$30
				0x60, // $8006: rts
			}, tt.branch...)
			opts := options.NewDisassembler(assembler.Ca65, arch.NES.String())
			disasm := testProgram(t, opts, cartridge.New(), input)
			disasm.executed = &executedCode{
				opcodes:  set.NewFromSlice([]int{0, 2, 4, 6}),
				operands: set.NewFromSlice([]int{1, 3, 5}),
			}

			assert.NoError(t, disasm.followCode(t.Context()))

			assert.Equal(t, []byte{0xa9, 0x30}, disasm.mapper.OffsetInfo(0x8004).Data)
			assert.True(t, disasm.mapper.OffsetInfo(0x8004).IsType(program.CodeOffset))
			assert.False(t, disasm.mapper.OffsetInfo(0x8007).IsType(program.CodeOffset))
		})
	}
}

func TestExecutedBranchDoesNotProveTargetExecution(t *testing.T) {
	for _, targetExecuted := range []bool{false, true} {
		t.Run(strconv.FormatBool(targetExecuted), func(t *testing.T) {
			// BNE points into the operand of LDA. The trace can contain BNE
			// without taking that branch. A second run can execute both starts.
			input := []byte{0xa5, 0, 0xd0, 1, 0xa9, 0x60, 0x60}
			dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cartridge.New(), input)
			dis.executed = &executedCode{
				opcodes:  set.NewFromSlice([]int{0, 2, 4, 6}),
				operands: set.NewFromSlice([]int{1, 3}),
			}
			if targetExecuted {
				dis.executed.opcodes.Add(5)
			} else {
				dis.executed.operands.Add(5)
			}
			assert.NoError(t, dis.followCode(t.Context()))
			assert.Equal(t, targetExecuted, len(dis.mapper.OffsetInfo(0x8005).Data) > 0)
			if !targetExecuted {
				assert.Equal(t, []byte{0xa9, 0x60}, dis.mapper.OffsetInfo(0x8004).Data)
				assert.Equal(t, "lda #$60", dis.mapper.OffsetInfo(0x8004).Code)
			}
		})
	}
}

func TestExecutedBranchToOperandUsesRelativeExpression(t *testing.T) {
	for _, assemblerName := range []string{assembler.Ca65, assembler.Asm6, assembler.Nesasm, assembler.Retroasm} {
		t.Run(assemblerName, func(t *testing.T) {
			for _, backward := range []bool{false, true} {
				input := []byte{0xa5, 0, 0xd0, 1, 0xa9, 0x60, 0x60}
				opcodes := []int{0, 2, 4, 6}
				operands := []int{1, 3, 5}
				delta := "+3"
				if backward {
					input = []byte{0xa9, 0, 0xd0, 0xfd, 0x60}
					opcodes = []int{0, 2, 4}
					operands = []int{1, 3}
					delta = "-1"
				}
				dis := testProgram(t, options.NewDisassembler(assemblerName, "nes"), cartridge.New(), input)
				dis.executed = &executedCode{
					opcodes:  set.NewFromSlice(opcodes),
					operands: set.NewFromSlice(operands),
				}
				assert.NoError(t, dis.followCode(t.Context()))
				pc := "*"
				if assemblerName == assembler.Asm6 {
					pc = "$"
				}
				branch := dis.mapper.OffsetInfo(0x8002)
				expected := "bne " + pc + delta
				if assemblerName == assembler.Retroasm {
					expected = "bne $8005"
					if backward {
						expected = "bne $8001"
					}
				}
				assert.Equal(t, expected, branch.Code)
				assert.False(t, branch.IsType(program.CodeAsData))
				assert.False(t, dis.mapper.OffsetInfo(0x8000).IsType(program.CodeAsData))
			}
		})
	}
}

func TestExecutedHintSplitsAnOwnedOperand(t *testing.T) {
	input := []byte{0xa9, 0x98, 0x60}
	dis := testProgram(t, options.NewDisassembler(assembler.Ca65, "nes"), cartridge.New(), input)
	dis.executed = &executedCode{
		opcodes: set.NewFromSlice([]int{0, 1, 2}),
	}
	dis.emulated = []uint16{0x8001}
	assert.NoError(t, dis.followExecutionFlow(t.Context()))
	dis.protectParsedOperands()
	assert.False(t, dis.IsProtectedOperand(0x8001))
	assert.NoError(t, dis.followCode(t.Context()))
	assert.Equal(t, []byte{0xa9}, dis.mapper.OffsetInfo(0x8000).Data)
	assert.True(t, dis.mapper.OffsetInfo(0x8000).IsType(program.CodeAsData))
	assert.Equal(t, "tya", dis.mapper.OffsetInfo(0x8001).Code)
	assert.Equal(t, "rts", dis.mapper.OffsetInfo(0x8002).Code)
}

func TestDisasmCutsInstructionOverExecutedOpcode(t *testing.T) {
	// The program takes the branch at $8002 and jumps from $8007 to $8006
	// through a pointer in RAM. The analysis decodes the instruction at
	// $8004 first, but the emulator executed an instruction in its bytes.
	input := []byte{
		0xa5, 0x00, // $8000: lda $00
		0xf0, 0x03, // $8002: beq $8007
		0x20, 0xea, // $8004: jsr $60EA
		0x60,             // $8006: rts
		0x6c, 0x00, 0x02, // $8007: jmp ($0200)
	}
	opts := options.NewDisassembler(assembler.Ca65, arch.NES.String())
	disasm := testProgram(t, opts, cartridge.New(), input)
	disasm.executed = &executedCode{
		opcodes:  set.NewFromSlice([]int{0, 2, 6, 7}),
		operands: set.NewFromSlice([]int{1, 3, 8, 9}),
	}
	disasm.emulated = []uint16{0x8006}

	assert.NoError(t, disasm.followCode(t.Context()))

	// The instruction at $8004 becomes data that ends before $8006.
	assert.Equal(t, []byte{0x20, 0xea}, disasm.mapper.OffsetInfo(0x8004).Data)
	assert.True(t, disasm.mapper.OffsetInfo(0x8004).IsType(program.CodeAsData))
	assert.Equal(t, []byte{0x60}, disasm.mapper.OffsetInfo(0x8006).Data)
	assert.True(t, disasm.mapper.OffsetInfo(0x8006).IsType(program.CodeOffset))
}

func TestViewAnalysisSkipsCallToExecutedOperand(t *testing.T) {
	// The exploration found calls to $E001 and $E003 in code of a guessed
	// bank. $E001 is the operand byte of an executed instruction.
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	opts := options.NewDisassembler(assembler.Ca65, arch.NES.String())
	dis := testProgram(t, opts, cart, nil)
	dis.executed = &executedCode{
		opcodes:  set.NewFromSlice([]int{0xe000}),
		operands: set.NewFromSlice([]int{0xe001}),
	}
	state := dis.mapper.PowerOn()
	view := mapper.View{
		State:   state,
		Mapping: dis.mapper.Mapping(state),
		Calls:   []uint16{0xe001, 0xe003},
	}

	next, err := dis.newViewAnalysis(t.Context(), view, newExplorationIndex(mapper.Exploration{}), nil)
	assert.NoError(t, err)
	assert.False(t, next.branchDestinations.Contains(0xe001))
	assert.True(t, next.branchDestinations.Contains(0xe003))
}
