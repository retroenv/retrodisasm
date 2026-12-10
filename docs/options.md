# Command-Line Options Reference

Complete reference for all retrodisasm command-line options.

## Usage

```
retrodisasm [options] [file]
```

## Parameters

### Input/Output

#### `-i string`
Input ROM file path.
```bash
retrodisasm -i game.nes -o game.asm
```

#### `-o string`
Output assembly file path. Defaults to `<input>.asm`. Use `-` for stdout.
```bash
retrodisasm -o output.asm input.nes
retrodisasm -o - input.nes > output.asm
```

#### `file` (positional)
Alternative way to specify input file.
```bash
retrodisasm input.nes -o output.asm
```

### System & Format

#### `-s string`
Target system: `nes`, `chip8`. Auto-detects from file extension if not specified.
```bash
retrodisasm -s nes game.bin
retrodisasm -s chip8 program.rom
```

Auto-detection rules:
* `.nes` → NES
* `.ch8` → CHIP-8
* `.rom` → CHIP-8

#### `-a string`
Assembler format. Default: `ca65`

Supported formats by system:
* **NES:** `asm6`, `ca65`, `nesasm`, `retroasm`
* **CHIP-8:** `retroasm`

```bash
retrodisasm -a asm6 -o output.asm input.nes
retrodisasm -a retroasm -o output.asm input.ch8
```

#### `-binary`
Treat input as raw binary without system-specific header.
```bash
retrodisasm -binary -base 8000 -o output.asm prg.bin
```

#### `-base string`
Base address for `-binary` mode in hexadecimal (e.g., `0200`, `8000`).
```bash
retrodisasm -binary -base C000 -o output.asm code.bin
```

### NES-Specific Options

#### `-chr[=file]`

Export CHR-ROM and reference it from the generated assembly with an `_chr_0000` label. Without a filename, the output uses the assembly filename with a `.chr` extension. Use the equals form to provide a custom filename.

```bash
retrodisasm -chr -o build/game.asm game.nes
# Writes build/game.chr and includes "game.chr" from build/game.asm

retrodisasm -chr=assets/tiles.chr -o build/game.asm game.nes
# Writes assets/tiles.chr and includes "../assets/tiles.chr"
```

This option requires an NES cartridge with CHR-ROM and is not available in `-binary` mode. With `-batch`, use bare `-chr` so each ROM receives its own derived filename.

#### `-c string`
ca65 linker configuration file path.
```bash
retrodisasm -c custom.cfg -o output.asm input.nes
```

#### `-annotations string`

Load ROM names, comments, code/data ranges and optional checksum validation from
an annotations file. See the [annotation guide](annotations.md).

```bash
retrodisasm -annotations game.ini -o output.asm input.nes
```

#### `-cdl string`

Code/Data Log file (.cdl) from emulators like FCEUX or Mesen.
```bash
retrodisasm -cdl game.cdl -o output.asm input.nes
```

#### `-emulate uint`

Run the NES program in an emulator for this number of frames before the
analysis. The code that the emulator executes, and the banks that it executes
in, are hints for the analysis. Use this option for programs that jump through
addresses in RAM or select banks with values from RAM, which the static
analysis cannot know. The emulator supports mappers 0, 1, 2, 3, 4, 7, 30, 34
(BNROM), 66, 71, 79, 94, 111, 180, 682, and 800. For other mappers, the analysis
continues without hints. The emulator presses Start and other buttons at
regular intervals. 3600 frames
(one minute of play time) take approximately 25 seconds. The default is 0, which
disables the emulation.
```bash
retrodisasm -emulate 3600 -o output.asm input.nes
```

#### `-split-banks`

Write each PRG bank to a separate assembly file and include those files from
the main output. Bank filenames are derived from the output filename.

```bash
retrodisasm -split-banks -o build/game.asm game.nes
# Writes build/game.asm and files such as build/game_000.asm
```

### Processing Options

#### `-batch string`
Batch process files matching glob pattern. Generates `<filename>.asm` for each match.
```bash
retrodisasm -batch "*.nes"
retrodisasm -batch "roms/*.ch8"
```

#### `-verify`
Verify output by reassembling and comparing to input. Requires the assembler (asm6, ca65, or nesasm) to be installed.
```bash
retrodisasm -verify -o output.asm input.nes
```

Verification uses the assembler specified with `-a` flag (default: ca65).

Note: Not compatible with `-output-unofficial`. Retroasm is not supported for verification.

#### `-quality`

Write NES quality signals to stderr, also in quiet mode. Heuristic signals
do not prove an error. With an execution sample, the report also shows
sampled coverage. It labels output that used `-emulate` or `-cdl` as hinted.

The report counts physical PRG ROM bytes and instruction starts. Aliases of
one ROM location do not add duplicate bytes, instructions, or warnings. A byte
that is code in one output view does not also count as data. A warning must
apply to each code view of its physical location. For example, a target that
one view resolves does not cause a `bad-target` warning for another view.
The report counts the suspicious instructions, which often are data that
the analysis decoded as code:

* `brk`, `decimal` (`sed`), and `unofficial` instructions.
* `unused-address`: an access to the unused CPU test or expansion area.
  PPU register mirrors use the access rules of their base register.
* `write-only-read` and `read-only-write`: a read of a write-only register,
  or a write to the PPU status register. Memory instructions that read and
  then write are checked for both access types.
* `rom-write`: a write to ROM on a cartridge with mapper 0.
* `bad-target`: a branch or jump in the bank to an address that is not the
  start of an instruction.
* `code-as-data`: an official instruction that the output writes as data
  bytes. `bit` instructions are not part of this count.

For an indexed absolute access, a hardware warning must apply to all 256
possible index values. The check includes PPU mirrors and address wrap.
The base address alone does not determine the effective address.

The report also counts possible missed code. The scan checks inside data
runs, including packed byte records and runs with initial padding. It caches
suffix results and decodes each byte once, without a candidate length limit.
A candidate must access hardware or call a subroutine, and end with a return
or jump. It must contain at least 8 bytes and 4 instructions. A direct branch,
jump, or call within the candidate must target an instruction start. If a
transfer targets an operand, the scan rejects the prefix through that transfer
and checks the suffix. Targets outside the candidate remain unknown; they can
use other banks or RAM. The report shows up to 20 candidate locations, with
their bank, CPU address, physical ROM offset, byte count, and instruction count.
These are heuristic candidates. An execution sample can prove that code overlaps;
the candidate scan alone cannot prove this.
Aliases do not add duplicate candidate starts or bytes. A location that is
code in another output view is excluded from the missed-code scan.

```bash
retrodisasm -quality -o output.asm input.nes
# quality: code 22798 bytes, data 9970 bytes, instructions 10703, suspicious 7 (0.07%), possible missed code 0 bytes in 0 runs
# quality:   unofficial       6
# quality:   code-as-data     1
# quality:   bank 0 $F349 ROM $007349: code-as-data
# quality:   bank 0 $F34A ROM $00734A: unofficial
```

#### `-quality-frames uint`

Measure the output against this many emulated frames and print the quality
report. This option does not add execution hints to the analysis. Use it to
measure static output. `-emulate` or `-cdl` can still be used separately to
produce hinted output; the report identifies that output. This option
requires a NES cartridge and cannot be used with `-binary`.
The emulator must support the mapper. A failed run returns an error.
Each input script runs for the requested frame count.

```bash
retrodisasm -quality-frames 120 -o output.asm input.nes
```

Sampled coverage counts decoded instructions, traced instructions emitted
as raw bytes, missing instructions, and operand conflicts. A raw instruction
does not count as decoded. A conflict is a traced instruction start at an
executed operand byte. A byte that also executed as an opcode is valid
overlapping code and is excluded from conflicts. Examples use physical ROM
offsets, so banks at the same CPU address remain distinct.
The raw count also shows an overlap count. This subset requires execution at
both the raw start and a later start inside its encoded instruction. The raw
output record must end at that later start in the same 8 KiB mapping window.
The check does not infer adjacent CPU bytes across mapping windows. These
overlapping raw starts remain in the raw count and do not count as decoded.
If an instruction crosses a CPU bank window, each operand uses the physical
bank mapped at its CPU address.

The percentages apply only to executed instructions. Unobserved traced
starts can be valid code. Exact reassembly is a separate check and does not
prove that code and data were classified correctly.
The evidence line separates decoded and raw starts outside the sample. It
also separates warnings at executed starts from warnings at other starts.
Execution confirms that an instruction start is code. It does not prove that
the output is correct. A hardware access warning in executed code is not
evidence that the instruction is data. The report does not estimate precision
from locations that the sample did not reach.

The `quality.Measure` and `quality.Compare` APIs support before/after checks
with one shared sample. Comparison requires the current measurement version
and matching PRG sizes, checksums, samples, and execution hint modes.
It reports gained and lost decoded
locations, newly missing locations, and added or removed conflicts. A net
gain does not hide a loss.

`OutputIssues` describes the output at raw and missing sampled starts. It
distinguishes data, table bytes, instruction operands, raw instructions,
missing records, and missing CPU views. Each record includes its owner and
up to three bytes from the sampled start. `ExecutedView` confirms a sampled
CPU address. Other CPU addresses describe output views only. Duplicate
records occur once. `LossDetails` contains these records for newly lost
coverage. Older reports can omit the details. The details describe the
output; they do not prove why the analysis produced it. They do not change
the coverage counts or regression rules.

Coverage also records all heuristic warnings by physical ROM offset and
reason, and all traced starts outside the sample. These lists have no example
limit. ROM aliases do not add duplicate locations. Comparison reports added
and removed warnings and unobserved starts. A new warning at one location is
not hidden by a removed warning at another location or by a lower suspicious
percentage. Added warnings are also grouped by execution evidence.
`NeedsReview` reports a measured regression, an added warning, an added or
removed unobserved start, or a change between decoded and raw code outside
the sample. Thus, removal of unobserved code cannot appear to be a measured
improvement only because the warning count decreases. These changes require
review; they are not confirmed errors. `Regressed` still reports only sampled
losses and conflicts. Valid new code can need review.

Coverage also records `CodeViews`. Each entry contains a physical ROM offset,
a CPU address, and the decoded or raw output form. Comparison reports
`AddedCodeViews` and `RemovedCodeViews`. A change requires review even when
another CPU address keeps the same physical start decoded. Duplicate views,
bank IDs, and label names do not change these counts. A physical execution
sample without CPU addresses cannot confirm a specific CPU address. Thus,
a view change alone does not set `Regressed`.

New emulator samples also record every executed opcode with its CPU address
in `Sample.Views`. The report measures these pairs separately from physical
coverage. `DecodedViews`, `RawViews`, and `MissingViews` require the same ROM
offset and CPU address in the output. A decoded alias at another CPU address
cannot cover the executed view. These checks do not confirm the other windows
of the execution mapping.

An executed opcode has priority only at its recorded CPU address and physical
ROM offset. Its alias at another CPU address cannot remove operand protection.
A candidate jump-table entry is rejected if either of its two bytes is an
executed opcode. This keeps a table from claiming adjacent executed code.

Comparison reports `GainedDecodedViews`, `LostDecodedViews`, and
`AddedMissingViews`. A lost decoded view or a newly missing view sets
`Regressed`, even when physical coverage stays the same. Both measurements
must use the same executed views. A sample without views still measures
physical coverage; it does not infer execution addresses from output views.

Comparison also reports `AddedRawOverlaps` and `RemovedRawOverlaps`.
These changes require review even when decoded coverage, warning counts,
and output views stay the same. They show a change in raw instruction
boundaries at sampled overlapping code. The starts remain raw code, so
these changes alone do not set `Regressed` or increase decoded coverage.

Indirect jump checks include both pointer reads. They use the NES CPU page
wrap rule and the existing hardware access warnings. For example,
`JMP ($428E)` on a mapper without expansion registers has an `unused-address`
warning. Such a jump also excludes a possible missed-code run. These warnings
do not prove that an instruction is data.

The current measurement version is 4. Comparison rejects older and unknown
versions, even when both snapshots have the same version. Measure both outputs
again with the current rules. Do not change the version number in a saved
snapshot: older snapshots lack the evidence needed for these checks.

### Output Formatting

#### `-nohexcomments`
Omit hex opcode bytes in assembly comments.

Default output:
```asm
lda #$10    ; $8002 A9 10
```

With `-nohexcomments`:
```asm
lda #$10    ; $8002
```

#### `-nooffsets`
Omit CPU and PPU addresses in assembly comments, including addresses on inline
CHR-ROM data.

Default output:
```asm
lda #$10    ; $8002 A9 10
```

With `-nooffsets`:
```asm
lda #$10    ; A9 10
```

#### `-z`
Include trailing zero bytes in banks. By default, trailing zeros are omitted for cleaner output.
```bash
retrodisasm -z -o output.asm input.nes
```

### Undocumented Opcodes (NES)

#### `-output-unofficial`
Use mnemonics for unofficial/undocumented 6502 opcodes instead of `.byte` directives.
```bash
retrodisasm -output-unofficial -o output.asm input.nes
```

Note: Not compatible with `-verify` as unofficial mnemonics may not be supported by all assemblers.

#### `-stop-at-unofficial`
Stop tracing execution at unofficial opcodes unless they are branched to explicitly.
```bash
retrodisasm -stop-at-unofficial -o output.asm input.nes
```

### Logging & Debugging

#### `-debug`
Enable debug logging for troubleshooting.
```bash
retrodisasm -debug -o output.asm input.nes
```

#### `-q`
Quiet mode. Suppress non-error output.
```bash
retrodisasm -q -o output.asm input.nes
```

## Examples

### Basic Disassembly
```bash
retrodisasm game.nes
retrodisasm -o custom.asm game.nes
```

### With Verification
```bash
retrodisasm -verify game.nes
```

### Using CDL File
```bash
retrodisasm -cdl game.cdl game.nes
```

### Batch Processing
```bash
retrodisasm -batch "roms/*.nes"
```

### Clean Output
```bash
retrodisasm -nohexcomments -nooffsets -o clean.asm game.nes
```

### Binary Mode
```bash
retrodisasm -binary -base 8000 -o prg.asm prg.bin
```

### CHIP-8 Disassembly
```bash
retrodisasm -s chip8 program.ch8
retrodisasm -s chip8 -batch "*.ch8"
```

### To Stdout
```bash
retrodisasm -o - game.nes | less
```

## Installation Requirements

Prebuilt releases are available for Linux, macOS, and Windows. Building from
source requires Go 1.25 or newer.

### Optional Dependencies

See [Assembler Setup](assemblers.md) for the supported toolchains, verification
compatibility, and installation instructions.
