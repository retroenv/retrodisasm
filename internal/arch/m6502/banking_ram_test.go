package m6502

import (
	"testing"

	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/assert"
)

func TestRAMConstantsJoinAndCapacity(t *testing.T) {
	var left, right ramConstants
	left.write(0x14, fullyKnown(0x30))
	left.write(0x15, fullyKnown(0xe7))
	right.write(0x15, fullyKnown(0xe7))
	right.write(0x14, fullyKnown(0x30))
	assert.Equal(t, left, right)
	right.write(0x14, fullyKnown(0x31))
	joined := left.join(right)
	assert.Equal(t, knownByte{
		value: 0x30,
		mask:  0xfe,
	}, joined.read(0x14))
	assert.Equal(t, fullyKnown(0xe7), joined.read(0x15))
	assert.Equal(t, ramConstants{
		written: left.written,
	}, left.join(ramConstants{}))
	left.write(0x14, knownByte{})
	assert.Equal(t, knownByte{}, left.read(0x14))
	assert.Equal(t, fullyKnown(0xe7), left.read(0x15))
	for address := byte(0); address < 20; address++ {
		left.write(uint16(address), fullyKnown(address))
		assert.Equal(t, fullyKnown(address), left.read(uint16(address)))
	}
}

func TestRAMConstantsWritesAndCalls(t *testing.T) {
	regs := registers{
		a: fullyKnown(0x42),
	}
	store := flowInstruction{
		op:      cpu6502.Opcodes[0x85],
		operand: 0x14,
	}
	regs = store.apply(nil, mapper.Snapshot{}, regs)
	load := flowInstruction{
		op:      cpu6502.Opcodes[0xad],
		operand: 0x814,
	}
	assert.Equal(t, fullyKnown(0x42), load.apply(nil, mapper.Snapshot{}, regs).a)
	for _, test := range []struct {
		name    string
		opcode  byte
		operand uint16
		want    knownByte
	}{
		{
			name:    "unknown indexed store",
			opcode:  0x95,
			operand: 0x10,
			want:    fullyKnown(0x42),
		},
		{
			name:    "unknown indirect store",
			opcode:  0x91,
			operand: 0x10,
			want:    fullyKnown(0x42),
		},
		{name: "read modify write", opcode: 0xe6, operand: 0x14, want: fullyKnown(0x43)},
		{name: "unofficial instruction", opcode: 0x1a},
	} {
		t.Run(test.name, func(t *testing.T) {
			ins := flowInstruction{
				op:      cpu6502.Opcodes[test.opcode],
				operand: test.operand,
			}
			next := ins.apply(nil, mapper.Snapshot{}, regs)
			assert.Equal(t, test.want, next.ram.read(0x14))
		})
	}
	callee, _ := inheritRegisters(regs, 0)
	assert.Equal(t, ramConstants{}, callee.ram)
	assert.Equal(t, regs.ram, composeRegisters(regs, callee).ram)
}

func TestExplorePreservedRAMBankPointer(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 4,
		PRG:    make([]byte, 0x10000),
	}
	copy(cart.PRG[0xe000:], []byte{
		0xa9, 0, 0x85, 0x16, 0xa9, 0xa0, 0x85, 0x17,
		0x20, 0, 0xe1, 0x6c, 0x16, 0,
	})
	copy(cart.PRG[0xe100:], []byte{0x20, 0, 0xe2, 0x60})
	copy(cart.PRG[0xe200:], []byte{
		0xa9, 7, 0x8d, 0, 0x80, 0xa9, 3, 0x85, 0x18, 0x8d, 1, 0x80, 0x60,
	})
	cart.PRG[0x6000] = 0x60
	copy(cart.PRG[0xfffc:], []byte{0, 0xe0})
	mem, ex := exploreTestCart(t, cart, mapper.ExplorationHints{})
	assert.True(t, markedEntry(mem, ex, func(key mapper.Mapping) bool {
		return key[5] == 0x6000
	}, 0xa000))
}

func TestKnownIndirectJumpPointers(t *testing.T) {
	regs := registers{}
	regs.ram.write(0xff, fullyKnown(0x23))
	regs.ram.write(0, fullyKnown(0x81))
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x6c],
		operand: 0xff,
	}
	target, known := ins.jumpTarget(nil, mapper.Snapshot{}, regs)
	assert.True(t, known)
	assert.Equal(t, uint16(0x8123), target)
	regs.ram.write(0, knownByte{})
	_, known = ins.jumpTarget(nil, mapper.Snapshot{}, regs)
	assert.False(t, known)

	cart := &cartridge.Cartridge{
		Mapper: 0,
		PRG:    make([]byte, 0x8000),
	}
	cart.PRG[0xff] = 0x34
	cart.PRG[0] = 0x82
	cart.PRG[0x100] = 0x90
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ins.operand = 0x80ff
	target, known = ins.jumpTarget(mem, mem.Snapshot(), registers{})
	assert.True(t, known)
	assert.Equal(t, uint16(0x8234), target)
}

func TestZeroPageIndexedAddressWrap(t *testing.T) {
	for _, opcode := range []byte{0x95, 0x96} {
		ins := flowInstruction{
			op:      cpu6502.Opcodes[opcode],
			operand: 0xff,
		}
		regs := registers{
			a: fullyKnown(1),
			x: fullyKnown(1),
			y: fullyKnown(1),
		}
		next := ins.apply(nil, mapper.Snapshot{}, regs)
		assert.Equal(t, fullyKnown(1), next.ram.read(0))
	}
}

func TestIndirectJumpDropsUnrelatedBankGuess(t *testing.T) {
	cart := &cartridge.Cartridge{
		Mapper: 9,
		PRG:    make([]byte, 0x10000),
	}
	cart.PRG[0xe100] = 0x60
	mem, err := mapper.New(&Arch6502{}, cart)
	assert.NoError(t, err)
	ex := newMappingExplorer(mem, mapper.ExplorationHints{}, false)
	state := mem.ResolveGuess(mem.PowerOn(), 0x8000)[0]
	loc := flowLocation{
		context: rootContext,
		state:   state,
		pc:      0x8000,
	}
	regs := registers{}
	regs.ram.write(0x14, fullyKnown(0))
	regs.ram.write(0x15, fullyKnown(0xe1))
	ins := flowInstruction{
		op:      cpu6502.Opcodes[0x6c],
		operand: 0x14,
	}
	ex.followInstruction(loc, loc, regs, ins)
	assert.NoError(t, ex.explore(t.Context()))
	assert.False(t, markedEntry(mem, ex, lowerBank(0), 0xe100))
	assert.True(t, markedEntry(mem, ex, lowerBank(-1), 0xe100))
}
