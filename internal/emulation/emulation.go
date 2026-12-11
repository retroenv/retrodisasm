// Package emulation runs a NES program in an emulator and records where its
// code starts in each PRG mapping. The bank exploration uses these locations
// as hints for mappings that the static analysis cannot find, for example
// banks that the program selects with values from RAM.
package emulation

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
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

	// Limit input allocation to one hour at 60 frames per second.
	maxFrames = 60 * 60 * 60
	// frameCycles is more than the CPU cycles of one frame.
	frameCycles = 40000
	// startFrames is the number of frames that the input holds Start or
	// Select.
	startFrames = 5
	// menuFrames is the number of frames at the start of a run in which the
	// menu scripts press Start. Most games pause on Start after the menus.
	menuFrames = 20 * 60
	// firstInputFrame is the first frame with input, after one second.
	firstInputFrame = 60
	// startInterval is the number of frames between Start presses.
	startInterval = 120
	// buttonFrames is the number of frames between button changes of the
	// scripts that do not use random values.
	buttonFrames = 30
	// randomButtonFrames is the number of frames between random button
	// changes.
	randomButtonFrames = 6
)

// inputScripts are the controller inputs of the runs. Each script reaches
// code that the other scripts do not reach, for example other menu entries,
// game modes, or levels.
var inputScripts = []func(frames uint64) []nes.InputEvent{
	buttonInputScript(false),
	buttonInputScript(true),
	randomInputScript(false),
	randomInputScript(true),
}

// gameButtons are the buttons of the scripts that do not use random values.
var gameButtons = []controller.Button{
	controller.Right,
	controller.Right | controller.A,
	controller.A,
	controller.Left | controller.B,
	controller.Down,
	controller.Up | controller.A,
	controller.Right | controller.B,
	0,
}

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
	// Starts includes the first instruction, the targets of JMP and JSR,
	// changes of mapping and other breaks in sequential execution.
	Starts []Location
	// Code holds the ROM offsets of the executed opcodes.
	Code []int
	// Views records every executed opcode with its CPU address.
	Views []mapper.InstructionLocation
	// Operands holds the ROM offsets of the operand bytes of the executed
	// instructions. An offset that the emulator also executed as an opcode
	// is not part of it.
	Operands []int
	// OperandViews records operand CPU addresses. A physical opcode at
	// another CPU address does not remove an operand view.
	OperandViews []mapper.InstructionLocation
	// Frames is the number of frames that each script completed.
	Frames uint64
}

// Run executes the cartridge from power-on for the frames of the options,
// once for each input script. The runs execute in parallel, and the result
// holds the code of all runs. The inputs press Start and change the other
// buttons, so that the program leaves title screens and runs game code. A
// panic or incomplete script returns an error before the results are combined.
func Run(ctx context.Context, cart *cartridge.Cartridge, opts Options) (Result, error) {
	if opts.Frames > maxFrames {
		return Result{}, fmt.Errorf("requested %d frames, limit is %d", opts.Frames, maxFrames)
	}
	results := make([]Result, len(inputScripts))
	errs := make([]error, len(inputScripts))
	var wg sync.WaitGroup
	for i, script := range inputScripts {
		wg.Go(func() {
			results[i], errs[i] = runScript(ctx, cart, opts, script(opts.Frames))
		})
	}

	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return Result{}, err
	}
	return mergeResults(results, opts.Frames)
}

// prgMapper reports the ROM offset that the emulated mapper maps at an address.
type prgMapper interface {
	PRGROMOffset(address uint16) (int, bool)
}

// executed holds the executed locations of one or more runs.
type executed struct {
	starts       set.Set[Location]
	code         set.Set[int]
	views        set.Set[mapper.InstructionLocation]
	operands     set.Set[int]
	operandViews set.Set[mapper.InstructionLocation]
}

// recorder collects the executed locations in the pre-execution hook.
type recorder struct {
	executed

	prg prgMapper
	rom []byte

	mapping mapper.Mapping
	valid   bool // the mapping is set

	next    uint16
	direct  bool // the previous instruction is a direct transfer in its window
	recheck bool // the previous instruction can change the mapping
}

func newExecuted() executed {
	return executed{
		starts:       set.New[Location](),
		code:         set.New[int](),
		views:        set.New[mapper.InstructionLocation](),
		operands:     set.New[int](),
		operandViews: set.New[mapper.InstructionLocation](),
	}
}

// add adds the locations of a result.
func (ex executed) add(result Result) {
	for _, start := range result.Starts {
		ex.starts.Add(start)
	}

	for _, offset := range result.Code {
		ex.code.Add(offset)
	}

	for _, view := range result.Views {
		ex.views.Add(view)
	}

	for _, offset := range result.Operands {
		ex.operands.Add(offset)
	}

	for _, view := range result.OperandViews {
		ex.operandViews.Add(view)
	}
}

// result returns the sorted locations. Operands that a run also executed as
// opcodes are not part of the result.
func (ex executed) result(frames uint64) Result {
	return Result{
		Starts:       set.SortedFunc(ex.starts, compareLocations),
		Code:         set.Sorted(ex.code),
		Views:        set.SortedFunc(ex.views, mapper.InstructionLocation.Compare),
		Operands:     withoutCode(ex.operands, ex.code, cmp.Compare[int]),
		OperandViews: withoutCode(ex.operandViews, ex.views, mapper.InstructionLocation.Compare),
		Frames:       frames,
	}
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
	if !ok || physical < 0 || physical >= len(r.rom) {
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
	r.views.Add(mapper.InstructionLocation{
		ROMOffset: physical,
		Address:   pc,
	})

	opcode := cpu6502.Opcodes[r.rom[physical]]
	size := uint16(instructionSize(opcode.Addressing))
	r.recordOperands(pc, physical, size)
	r.next = pc + size
	r.direct = !isTransfer(ins)
	if isStore(ins) {
		// A store can change the mapping of any window. The next instruction
		// compares the mapping again.
		r.recheck = true
	}
}

func (r *recorder) recordOperands(pc uint16, physical int, size uint16) {
	for i := 1; i < int(size); i++ {
		address := pc + uint16(i)
		if address < prgStartAddress {
			continue
		}
		operand := physical + i
		ok := true
		// An operand in the next CPU window can use another physical bank.
		if address/windowSize != pc/windowSize {
			operand, ok = r.prg.PRGROMOffset(address)
		}

		if ok && operand >= 0 && operand < len(r.rom) {
			r.operands.Add(operand)
			r.operandViews.Add(mapper.InstructionLocation{
				ROMOffset: operand,
				Address:   address,
			})
		}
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

// runScript executes the cartridge with one controller input.
func runScript(ctx context.Context, cart *cartridge.Cartridge, opts Options,
	inputs []nes.InputEvent) (result Result, err error) {

	defer func() {
		if recovered := recover(); recovered != nil {
			result = Result{}
			err = fmt.Errorf("emulator failed: %v", recovered)
		}
	}()
	return run(ctx, cart, opts, inputs)
}

func run(ctx context.Context, cart *cartridge.Cartridge, opts Options, inputs []nes.InputEvent) (Result, error) {
	rec := &recorder{
		executed: newExecuted(),
		rom:      cart.PRG,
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
		Inputs:    inputs,
	})
	if err := ctx.Err(); err != nil {
		return Result{}, fmt.Errorf("running emulator: %w", err)
	}
	if outcome.Reason != nes.ExitSuccess {
		return Result{}, fmt.Errorf("emulator %s after %d of %d frames: %s", outcome.Reason,
			outcome.CompletedFrames, opts.Frames, outcome.Error)
	}

	return rec.result(outcome.CompletedFrames), nil
}

// isTransfer identifies instructions that always start a new sequence.
// The hook also detects a taken branch when the next address changes.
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

// buttonInputScript returns an input that presses Start for a few frames
// every two seconds. With menuOnly, the input presses Start only in the menus
// at the start of a run, so that the game does not pause later. In between,
// the other buttons change every half second.
func buttonInputScript(menuOnly bool) func(frames uint64) []nes.InputEvent {
	return func(frames uint64) []nes.InputEvent {
		var events []nes.InputEvent
		for frame := uint64(firstInputFrame); frame+startFrames < frames; frame += buttonFrames {
			if (!menuOnly || frame < menuFrames) && frame%startInterval == 0 {
				events = append(events, press(frame, controller.Start)...)
				continue
			}
			events = append(events, nes.InputEvent{
				Frame:   frame,
				Buttons: gameButtons[(frame/buttonFrames)%uint64(len(gameButtons))],
			})
		}

		return events
	}
}

// randomInputScript returns an input that presses Start in the menus and
// then changes the other buttons to random values every few frames. With
// menu selection, the input also presses Select in the menus, which selects
// other menu entries in many games. The random values are the same in each
// run, so that the output does not change.
func randomInputScript(menuSelection bool) func(frames uint64) []nes.InputEvent {
	return func(frames uint64) []nes.InputEvent {
		rng := rand.New(rand.NewPCG(1, 2))
		var events []nes.InputEvent
		for frame := uint64(firstInputFrame); frame+startFrames < frames; frame += randomButtonFrames {
			switch {
			case frame < menuFrames && frame%startInterval == 0:
				events = append(events, press(frame, controller.Start)...)

			case menuSelection && frame < menuFrames && frame%240 == 90:
				events = append(events, press(frame, controller.Select)...)

			case frame >= menuFrames:
				events = append(events, nes.InputEvent{
					Frame:   frame,
					Buttons: randomButtons(rng),
				})
			}
		}

		return events
	}
}

// randomButtons returns random direction and action buttons. Opposite
// directions are not pressed together.
func randomButtons(rng *rand.Rand) controller.Button {
	buttons := controller.Button(rng.IntN(256)) &^ (controller.Start | controller.Select)
	if buttons&controller.Left != 0 {
		buttons &^= controller.Right
	}

	if buttons&controller.Up != 0 {
		buttons &^= controller.Down
	}

	return buttons
}

// press returns the events that press the button for a few frames.
func press(frame uint64, button controller.Button) []nes.InputEvent {
	return []nes.InputEvent{
		{
			Frame:   frame,
			Buttons: button,
		},
		{Frame: frame + startFrames},
	}
}

// mergeResults combines the code only if each script completed all frames.
func mergeResults(results []Result, frames uint64) (Result, error) {
	merged := newExecuted()
	for i, result := range results {
		if result.Frames != frames {
			return Result{}, fmt.Errorf("script %d completed %d of %d frames", i+1, result.Frames, frames)
		}
		merged.add(result)
	}

	return merged.result(frames), nil
}

// withoutCode returns the sorted operand locations that are no opcode
// locations. A program can execute an operand byte as an opcode, for example
// after a branch into an instruction.
func withoutCode[T comparable](operands, code set.Set[T], compare func(a, b T) int) []T {
	var result []T
	for operand := range operands {
		if !code.Contains(operand) {
			result = append(result, operand)
		}
	}

	slices.SortFunc(result, compare)

	return result
}

func compareLocations(a, b Location) int {
	if c := slices.Compare(a.Mapping[:], b.Mapping[:]); c != 0 {
		return c
	}
	return int(a.Address) - int(b.Address)
}
