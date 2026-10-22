// Package emulation runs a NES program in an emulator and records where its
// code starts in each PRG mapping. The bank exploration uses these locations
// as hints for mappings that the static analysis cannot find, for example
// banks that the program selects with values from RAM.
package emulation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/retroenv/nesgoemu/pkg/controller"
	"github.com/retroenv/nesgoemu/pkg/nes"
	"github.com/retroenv/retrodisasm/internal/mapper"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/arch/system/nes/cartridge"
	"github.com/retroenv/retrogolib/set"
)

const (
	windowSize      = 0x2000
	prgStartAddress = 0x8000

	// frameCycles is more than the CPU cycles of one frame.
	frameCycles = 40000
	// startFrames is the number of frames that the input holds Start.
	startFrames = 5
)

// Options bounds an emulator run.
type Options struct {
	Frames  uint64
	Timeout time.Duration
}

// Location is an executed instruction in the PRG mapping of its execution.
type Location struct {
	Mapping mapper.Mapping
	Address uint16
}

// Result contains the executed code of an emulator run.
type Result struct {
	// Starts are the executed instructions that do not follow the previous
	// instruction in the same mapping: targets of indirect jumps, returns,
	// interrupts, transfers to another CPU window, and the instructions after
	// a mapping change. Direct transfers in the same window are not part of
	// the result, because the exploration follows them.
	Starts []Location
	// Code holds the ROM offsets of the executed opcodes.
	Code   []int
	Frames uint64
}

// Run executes the cartridge from power-on for the frames of the options. The
// input presses Start at regular intervals and changes the other buttons,
// so that the program leaves title screens and runs game code. A panic of the
// emulator is returned as an error.
func Run(ctx context.Context, cart *cartridge.Cartridge, opts Options) (result Result, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result, err = Result{}, fmt.Errorf("emulator failed: %v", recovered)
		}
	}()
	return run(ctx, cart, opts)
}

// prgMapper reports the ROM offset that the emulated mapper maps at an address.
type prgMapper interface {
	PRGROMOffset(address uint16) (int, bool)
}

// recorder collects the executed locations in the pre-execution hook.
type recorder struct {
	prg     prgMapper
	rom     []byte
	mapping mapper.Mapping
	valid   bool // the mapping is set
	next    uint16
	direct  bool // the previous instruction is a direct transfer in its window
	recheck bool // the previous instruction can change the mapping

	starts set.Set[Location]
	code   set.Set[int]
}

// hook records the instruction at the program counter. An emulator error
// stops the run, so the hook only reads state.
func (r *recorder) hook(cpu *cpu6502.CPU, ins *cpu6502.Instruction, _ ...any) {
	pc := cpu.State().PC
	if pc < prgStartAddress {
		r.valid = false
		return
	}
	physical, ok := r.prg.PRGROMOffset(pc)
	if !ok || physical >= len(r.rom) {
		r.valid = false
		return
	}

	start := !r.valid || pc != r.next || !r.direct
	changed := !r.valid || r.mapping[pc/windowSize] != physical-int(pc%windowSize)
	if !changed && r.recheck {
		changed = r.currentMapping() != r.mapping
	}
	r.recheck = false
	if changed {
		r.mapping = r.currentMapping()
		r.valid = true
		start = true
	}
	if start {
		r.starts.Add(Location{
			Mapping: r.mapping,
			Address: pc,
		})
	}
	r.code.Add(physical)

	opcode := cpu6502.Opcodes[r.rom[physical]]
	size := uint16(instructionSize(opcode.Addressing))
	r.next = pc + size
	r.direct = !isTransfer(ins)
	if isStore(ins) {
		// A store can change the mapping of any window. The next instruction
		// compares the mapping again.
		r.recheck = true
	}
}

func (r *recorder) currentMapping() mapper.Mapping {
	var mapping mapper.Mapping
	for i := range mapping {
		mapping[i] = -1
	}
	for window := prgStartAddress / windowSize; window < len(mapping); window++ {
		if offset, ok := r.prg.PRGROMOffset(uint16(window * windowSize)); ok && offset < len(r.rom) {
			mapping[window] = offset
		}
	}
	return mapping
}

func run(ctx context.Context, cart *cartridge.Cartridge, opts Options) (Result, error) {
	rec := &recorder{
		rom:    cart.PRG,
		starts: set.New[Location](),
		code:   set.New[int](),
	}
	// The emulator can write to the cartridge memory, for example to CHR RAM.
	// It runs on a copy, so that the output keeps the ROM data.
	emulated := *cart
	emulated.PRG = slices.Clone(cart.PRG)
	emulated.CHR = slices.Clone(cart.CHR)
	emulated.Trainer = slices.Clone(cart.Trainer)

	sys, err := nes.NewSystem(nes.NewOptions(
		nes.WithCartridge(&emulated),
		nes.WithDisabledGUI(),
		nes.WithDisabledAudio(),
		nes.WithCPUPreExecutionHook(rec.hook),
	))
	if err != nil {
		return Result{}, fmt.Errorf("creating emulator: %w", err)
	}
	prg, ok := sys.Bus.Mapper.(prgMapper)
	if !ok {
		return Result{}, errors.New("emulator mapper does not report PRG offsets")
	}
	rec.prg = prg

	outcome := sys.Run(ctx, nes.RunOptions{
		Frames:    opts.Frames,
		MaxCycles: opts.Frames * frameCycles,
		Timeout:   opts.Timeout,
		Inputs:    inputScript(opts.Frames),
	})
	if outcome.Reason == nes.ExitInvalidOptions {
		return Result{}, fmt.Errorf("running emulator: %s", outcome.Error)
	}

	return Result{
		Starts: set.SortedFunc(rec.starts, compareLocations),
		Code:   set.Sorted(rec.code),
		Frames: outcome.CompletedFrames,
	}, nil
}

// isTransfer reports whether the instruction can continue at another address
// than the next one. Only conditional branches of these continue in the same
// window, but a branch target is found by the exploration as well, so a
// taken branch does not need a start.
func isTransfer(ins *cpu6502.Instruction) bool {
	switch ins.Name {
	case cpu6502.JmpName, cpu6502.JsrName, cpu6502.RtsName, cpu6502.RtiName, cpu6502.BrkName:
		return true
	}
	return false
}

func isStore(ins *cpu6502.Instruction) bool {
	switch ins.Name {
	case cpu6502.StaName, cpu6502.StxName, cpu6502.StyName, cpu6502.IncName, cpu6502.DecName,
		cpu6502.AslName, cpu6502.LsrName, cpu6502.RolName, cpu6502.RorName:
		return true
	}
	return ins.Unofficial
}

func instructionSize(addressing cpu6502.AddressingMode) int {
	switch addressing {
	case cpu6502.ImpliedAddressing, cpu6502.AccumulatorAddressing:
		return 1
	case cpu6502.AbsoluteAddressing, cpu6502.AbsoluteXAddressing, cpu6502.AbsoluteYAddressing,
		cpu6502.IndirectAddressing:
		return 3
	default:
		return 2
	}
}

// inputScript returns the controller input for a run. Start is pressed for
// a few frames every two seconds. In between, the other buttons change every
// half second.
func inputScript(frames uint64) []nes.InputEvent {
	pattern := []controller.Button{
		controller.Right,
		controller.Right | controller.A,
		controller.A,
		controller.Left | controller.B,
		controller.Down,
		controller.Up | controller.A,
		controller.Right | controller.B,
		0,
	}
	var events []nes.InputEvent
	for frame := uint64(60); frame+startFrames < frames; frame += 30 {
		if frame%120 != 0 {
			events = append(events, nes.InputEvent{
				Frame:   frame,
				Buttons: pattern[(frame/30)%uint64(len(pattern))],
			})
			continue
		}
		events = append(events,
			nes.InputEvent{
				Frame:   frame,
				Buttons: controller.Start,
			},
			nes.InputEvent{Frame: frame + startFrames},
		)
	}
	return events
}

func compareLocations(a, b Location) int {
	if c := slices.Compare(a.Mapping[:], b.Mapping[:]); c != 0 {
		return c
	}
	return int(a.Address) - int(b.Address)
}
