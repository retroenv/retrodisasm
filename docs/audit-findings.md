# Audit findings and repair plan

**Reviewed 2026-12-11 against `2e1c4b2` and local `main` at `255d6c2`.** The original audit was on December 10. The crash in C1 and the inaccurate limit comment in C16 were corrected in `2e1c4b2`. Vector handling and the other C16 items remain open. The original gate results below apply to `82f23d8`. This review checked the subsequent diff and source references without rerunning the temporary reproductions.

## Suggested order

| When | Findings | First check |
|---|---|---|
| Protect inputs and validation on `main` | A5, A4, B1 | Use disposable files. Reject output aliases before opening a writer, catch byte mismatches and ensure `-verify` actually runs. |
| Before relying on new corpus results | E1, E2 and [sampling integrity](work-branch-changes.md#104-sampling-integrity) | Fail visibly on incomplete runs and damaged samples. Distinguish tool errors from regressions. |
| Before or alongside S3 dispatch work | A1, A2, C2 on `main`, C3 in Part 14a | Exercise overlapping tables, final words, JMP versus JSR and protected operands. Carry C1 with Part 56. |
| Other input boundaries | A3, A6, A7, B7 | Test full address ranges, empty and truncated programs and meaningful trailing zeros. |
| Output and CLI contracts | B2–B6, C10 | Capture streams and exit status. Verify paths and unsupported combinations before output creation. |
| Banked analysis | C4–C9, C11–C15 | Start with the C13 panic. Measure each change separately and include negative controls. C9 also affects `main`. |
| Maintenance and documentation | B8, C16, D1, D2 | Add regression coverage with the relevant fixes and update examples with their behavior. |

For each fix record the failing fixture, owning revision, passing test, affected stage and outstanding decisions. Keep this plan on the planning branch. The [merge plan](work-branch-changes.md#2-excluded-work) excludes it from delivery.

## 1. Scope and method

| Item | Value |
|------|-------|
| Audited tree | Branch `bank-views-emulation` at `82f23d8` |
| Compared with | Local `main` at `255d6c2` |
| Gates on the audited tree | `go build ./...`, `go vet ./...`, `go test -timeout 180s -race ./...`, `golangci-lint run` (`v2.16.0`), and `retrogolint` `v1.0.13` (the pin of the branch) passed. `retrogolint` `v1.0.14` (the pin of `main`) reported 64 violations; see `docs/work-branch-changes.md`, section 10.1 |
| Other checks | `go mod tidy -diff` printed nothing. `govulncheck ./...` found no vulnerability. The coverage command of the `codecov` workflow passed in 16 seconds with 74.1% total coverage |

Five reviewers read the non-test code of all packages. The audit distinguished these forms of evidence.

- **CLI reproduction.** The audit ran the program directly and recorded its behavior.
- **Both trees:** a test of the audit failed on the branch and on a copy of `main`.
- **Branch only:** a test of the audit failed on the branch and passed on a copy of `main`.
- **Reviewer test:** a reviewer wrote a temporary test or ran the built program, and reported the output. The audit did not run it again.
- **Read:** the audit confirmed the defect in the code and did not run it.

The original temporary tests are absent. The descriptions below include reproducer details where known. Turn each one into a failing regression test on the owning tree before changing the implementation. Preserve the distinction between direct reproduction, a reviewer report and source inspection.

- **`main`** means shared behavior. Fix it on the target and keep the fix in later extractions. Confirm the failure there first when only the source branch was tested.
- **Branch** means work introduced on `bank-views-emulation`. Record the correction alongside the owning part in the [merge plan](work-branch-changes.md#7-mixed-file-ownership). A later branch commit cannot change the pinned extraction automatically. Check analysis changes against [the same saved samples](bank-quality-resume.md#5-measurement-rules-and-results).
- **Closure** requires the affected package tests, the relevant end-to-end check below and the [project gates](work-branch-changes.md#3-merge-method-and-common-checks) on the actual candidate. Record an accepted behavior exception explicitly. A passing historical gate alone cannot close an item.

## 2. Exact reassembly and crashes

### A1. Overlapping pointer tables lose two ROM bytes and leave an undefined label

- **Priority:** high. **Where:** `main`. **Evidence:** both trees.
- **Problem:** `processJumpEngineEntry` (`internal/jumpengine/jumpengine.go`) can make a `.word` record at address X+1 while the record at X still owns X and X+1. In the path for one mapping (`analyzeMappings` returns `dis.analyze`), no code repairs this. The writer skips the record with the label at X+1.
- **Input:** NROM. Table A at `$8040` has the bytes `00 81 00 82`. A second dispatcher uses a table at `$8043`, and its code is the target of the second pointer of table A. The output has `lda _jump_table_8043,X`, but no line defines `_jump_table_8043`, and the bytes at `$8044` and `$8045` are not in the output.
- **Note:** the path that merges bank views repairs the overlap with `splitLabeledRecords` (called from `internal/disasm/merge.go`, defined in `internal/disasm/banks.go`). The same input on an MMC2 cartridge gives correct output.
- **Proposed change:** when `offsetInfo1` is the second byte of a pointer record, make the earlier record one byte long. As a second protection, make the writer return an error for a `FunctionReference` record with empty `Data`.
- **Acceptance check.** The NROM fixture defines the label once, emits all six bytes exactly once and reassembles byte for byte. Keep the MMC2 case as a branch control.

### A2. `LastNonZeroByte` removes a last pointer that has a zero low byte

- **Priority:** high. **Where:** `main`. **Evidence:** both trees.
- **Problem:** `isZeroByte` in `internal/program/prg.go` examines only `Data[0]`, and `FunctionReference` is not one of the types that keep a record. A two-byte `.word` record with the bytes `00 xx`, without label and comment, counts as padding.
- **Input:** NROM with a pointer table at `$FFF6` (`00 81 00 82`) immediately before the vectors, with `-nohexcomments -nooffsets`. The line `.word _label_8200` is not in the output, so `$FFF9` reassembles as `$00`.
- **Proposed change:** keep a record when a byte of `Data` is not zero or when `Code` is not empty.
- **Acceptance check.** Both `.word` lines survive with comments disabled, the rebuilt bytes match through the vectors and plain trailing zero padding can still be omitted.

### A3. Binary mode decodes nothing when the image ends at `$10000`

- **Priority:** high for `-binary`. **Where:** `main`. **Evidence:** both trees.
- **Problem:** `isValidCodeAddress` in `internal/disasm/parser.go` calculates `codeEnd := dis.codeBaseAddress + uint16(len(dis.cart.PRG))`. For a 32 KiB image at `$8000`, or a 16 KiB image at `$C000`, the result is 0, and the function rejects each address.
- **Input:** `-binary` with a 32 KiB image that starts with `a9 42 8d 00 03 4c 00 80`. The output is only `.byte` lines. The bytes are exact, and the program shows no message.
- **Proposed change:** compute the exclusive end in `int` and reject addresses at or beyond it. Keep the lower bound and architecture-specific exclusions.
- **Acceptance check.** A test decodes `lda #$42` for a 32 KiB image at `$8000` and for a 16 KiB image at `$C000`. A smaller image still rejects its first out-of-range address.

### A4. `-verify` accepts a ROM that is not identical to the input

- **Priority:** high. **Where:** `main`. **Evidence:** the audit ran the program: a mapper 0 ROM with 23 added bytes gives "Verification successful" and exit status 0.
- **Problem:** `compareCartridgeDetails` in `internal/verification/verification.go` compares the parsed fields (PRG, CHR, trainer, mapper, and header data). It does not compare the file bytes or the file length. The loader also ignores bytes after the CHR data (`internal/loader/loader.go`).
- **Second effect (reviewer test):** with `-a nesasm`, `nesasm` 3.6 writes `$08` to header byte 7 of an iNES 1.0 ROM that has CHR ROM, and the verification accepts it. For a ROM with CHR RAM, the verification fails with a header mismatch. `internal/pipeline/banks_test.go` skips this case with the text "NESASM changes legacy mapper headers during reassembly", but `docs/assemblers.md` states that `nesasm` supports `-verify`.
- **Proposed change.** Retain field-level diagnostics and compare the complete byte streams, including length. Decide whether to offer a separately documented compatibility mode for NESASM header normalization. Describe any exceptions in [assembler setup](assemblers.md) and [the NES guide](nes.md).
- **Acceptance check.** An unchanged ROM succeeds and trailing bytes, a header-only change and a PRG change each fail strict verification with nonzero status. Test with synthetic buffers in `internal/verification` and confirm the CLI result using a supported assembler. Until then use a separate file comparison for exact reassembly.

### A5. An output path that is equal to the input path destroys the input

- **Priority:** high. **Where:** `main`. **Evidence:** the audit ran the program: `retrodisasm -q -o same.nes same.nes` returns "reading header: EOF", and `same.nes` then has 0 bytes.
- **Problem:** `createWriter` in `internal/fileprocessor/processor.go` calls `os.Create` before the pipeline loads the ROM. An input file with the extension `.asm` has the same effect without `-o`, because the default output name is then the input name.
- **Related (reviewer test):** each failed run leaves an empty output file, for example `missing.asm` for an input that does not exist.
- **Proposed change.** Check destinations before any truncating open. Compare cleaned absolute paths and use `os.SameFile` for existing aliases, including symlinks and hard links. Check default names and generated bank and CHR files. On the branch, apply the same protection to the direct writer in `qualityprobe measure` (Part 49). Defer output creation until input validation succeeds.
- **Acceptance check.** Disposable fixtures for explicit, implicit and aliased paths return an error with identical input hashes. A missing input leaves no empty assembly file. A distinct writable output still works.

### A6. A CHIP-8 program that leaves the ROM causes a panic

- **Priority:** medium. **Where:** `main` (`internal/arch/chip8` and `internal/loader` have no branch change). **Evidence:** reviewer test.
- **Problem:** `isValidCodeAddress` has an upper limit only for `-binary`. `OffsetInfo` returns nil after the end of the ROM, and `setOffsetContext` (`internal/disasm/parser.go`) uses the nil value. An empty CHIP-8 file also loads without error, and `Chip8.Initialize` (`internal/arch/chip8/chip8.go`) then uses the nil result of `OffsetInfo($200)`.
- **Input:** an empty file with `-s chip8` panics in the pipeline. The reviewer tests also panic for PRG data of the exact program size, for example `60 01` (the flow continues at `$202`) and `1F 00` (a jump to `$F00`). The command-line loader pads a CHIP-8 file to 16 KiB, so the second case needs a program that the loader does not pad.
- **Proposed change:** return an error from the loader for an empty PRG, and return false from `isValidCodeAddress` when `OffsetInfo` is nil.
- **Acceptance check.** Tests show an error for the empty file and no panic for the two programs.

### A7. Binary mode reads memory without a limit check

- **Priority:** low. **Where:** `main`. **Evidence:** reviewer test.
- **Problem:** `Mapper.ReadMemory` (`internal/mapper/mapper.go`) and `Arch6502.ReadMemory` (`internal/arch/m6502/params.go`) index the PRG without a check. For a NES cartridge, `Arch6502.ReadMemory` reads addresses below `$2000` from the CHR data, which is not CPU memory, and which is empty for a cartridge with CHR RAM.
- **Input:** PRG data of the exact sizes `a9`, `a9 42 ad`, and `4c 00` in binary mode panic with "index out of range". The command line reaches this only when the file size is an exact multiple of 16 KiB and the last instruction is cut.
- **Proposed change:** return an error from `ReadMemory` for an address without a PRG byte, and remove the CHR case.
- **Acceptance check.** The three inputs return an error without a panic. Include an exact 16 KiB CLI input ending in a cut instruction and a valid final instruction as a control.

## 3. Command line and output files

These items concern shared code on `main`. For B5, validate `-emulate` on the source and at S12 when the target gains that option. Keep the S2 `-quality` checks on `main`.

### B1. Flags after the input file can be ignored

- **Priority:** high. **Evidence:** the audit ran the program: `retrodisasm -q n.nes -a nesasm -verify -bogusflag` returns exit status 0, writes ca65 output, and does no verification.
- **Problem:** `ParseFlags` in `internal/cli/cli.go` discards the arguments that `fs.Parse` does not use. `docs/options.md` shows the options after the file in one example.
- **Proposed change:** return a usage error when arguments stay after the parse, or parse the options after the file.
- **Acceptance check.** A post-file flag is either applied or rejected with a usage error. Unknown flags and an extra positional path cannot silently succeed. Test both `-i file` and positional input. Preserve the explicit handling of `-chr` by `normalizeCHRArguments` and respect `--`.

### B2. Log lines go to standard output

- **Priority:** medium. **Evidence:** reviewer test, and read: `internal/config/config.go` does not set `cfg.Output`.
- **Problem:** `-o -` writes the assembly and the log lines to the same stream. Error messages also go to standard output. In batch mode, `closeWriter` closes `os.Stdout` after the first file, so the second file fails and its error message is lost.
- **Proposed change:** this is a decision for the user, because the project guide documents that logs go to standard output. If the decision is to change it, set the log output to standard error and do not close `os.Stdout`.
- **Acceptance check.** The agreed stream behavior is documented and tested. With assembly on stdout, check two batch inputs, diagnostics on the chosen stream and a usable stdout after the first file.

### B3. Exit status

- **Priority:** medium. **Evidence:** the audit ran `-h`: exit status 1 and the usage text two times. Reviewer tests for the other cases.
- **Problem:** `-h` returns 1. An interrupt (Ctrl+C) prints "Operation cancelled" and returns 0, also when an earlier file of a batch failed. A batch pattern that matches no file returns 0 with no message.
- **Proposed change:** return 0 for `-h` with one usage text, a status that is not 0 for an interrupt, and an error for an empty batch.
- **Acceptance check.** Tests of `main` or of `internal/cli` show these three results.

### B4. `-split-banks` writes file names that the `.include` lines do not use

- **Priority:** medium. **Evidence:** reviewer test, and read.
- **Problem:** `generateBankFilename` in `internal/pipeline/pipeline.go` keeps the extension of the output file. The four copies of `bankFilename` in `internal/assembler/asm6/file.go`, `ca65/file.go`, `nesasm/file.go`, and `retroasm/nes.go` always use `.asm`. With `-o out.s`, the program writes `out_bank_0.s` and includes `out.s_bank_0.asm`. With `-o -`, it writes files with the names `-_bank_0` and higher. `docs/options.md` gives the example name `build/game_000.asm`, but the real name is `build/game_bank_0.asm`.
- **Proposed change:** use one function for both sides, reject `-split-banks` with `-o -`, and correct the example in `docs/options.md`.
- **Acceptance check.** A test with `-split-banks -o out.s -verify` passes. Check every writer’s include paths against the actual filenames for `.s` and `.asm`, and reject stdout before writing any files.

### B5. Option values that are ignored without a message

- **Priority:** low to medium. **Evidence:** reviewer tests.
- **Problem:**
  - `-base zzzz` is ignored and the default `$8000` is used. `-base` without `-binary` changes the code base of an iNES ROM, and the output does not reassemble.
  - An unknown `-s` value becomes automatic detection (`internal/detector/detector.go` discards the result of `SystemFromString`).
  - `-c` is parsed and documented (`docs/options.md`, `docs/nes.md`, `docs/annotations.md`), but no code reads `Parameters.Config`. The ca65 command in `docs/nes.md` fails without a linker configuration ("Missing memory area assignment for segment 'TILES'"). The configuration exists only as a temporary file during `-verify`.
  - `-quality` prints nothing for CHIP-8. `-emulate` is ignored for CHIP-8. `-verify` with `-binary`, with `-a retroasm`, or with `-o -` fails only after the complete run.
- **Proposed change:** return an error for an invalid `-base` and `-s` value. Reject the combinations in `validateOptionCombinations`. Remove `-c`, or use it to write the linker configuration.
- **Acceptance check.** Table-driven tests cover each invalid or unsupported combination before analysis or output creation. For any retained option, assert the documented effect, including a usable linker configuration if `-c` remains.

### B6. External assemblers and temporary files

- **Priority:** low. **Evidence:** reviewer tests and read.
- **Problem:** an output name that starts with `-` goes to the assembler as an option (`external.go` of `ca65`, `asm6`, and `nesasm`). `-verify -debug` writes the assembled ROM to `./debug.asm` and keeps it. The temporary files of the verification are not closed (`internal/verification/verification.go`, `internal/assembler/ca65/external.go`).
- **Proposed change:** add `./` before a relative file name, give the debug ROM a different name, and close the temporary files.
- **Acceptance check.** `-verify -o -dash.asm` works with a supported assembler, temporary files close on success and failure, and debug output cannot overwrite a pre-existing `debug.asm`.

### B7. CHIP-8 output

- **Priority:** medium. **Evidence:** reviewer tests.
- **Problem:** a CHIP-8 ROM that ends in zero bytes reassembles to a shorter file (18 bytes became 15), because `getCHIP8EndIndex` in `internal/assembler/retroasm/chip8.go` removes the last zero bytes and the loader pads the input to 16 KiB. With `-z`, the output has 16374 `.byte` lines and `retroasm` rejects it. The examples in `README.md` and `docs/chip8.md` have no `-a retroasm` and fail with "assembler 'ca65' is not supported for system 'chip8'".
- **Proposed change:** keep the input length for CHIP-8 output, and select `retroasm` for CHIP-8 by default or add `-a retroasm` to the examples.
- **Acceptance check.** A CHIP-8 test ROM with zero bytes at its end reassembles to the same bytes, and the README example runs.

### B8. Dead code and a constant that does not agree with the code

- **Priority:** low. **Evidence:** reviewer search in `internal` and `main.go`, tests included.
- `cli.UsageError.msg` is not assigned, so `Error()` returns an empty string.
- `ca65.Config.PRGSize` is written and not read.
- `options.Disassembler.AssemblerSupportsUnofficial` is not set to true in the module. The branch in `internal/arch/m6502/code.go` that uses it does not run.
- `symbols.Bank.Items` has no caller. `Bank.Has` and `Manager.Has` have callers only in tests.
- `chrBanks` in `internal/assembler/nesasm/bank.go` has a parameter that is only incremented.
- `JumpContextInfo` in `internal/jumpengine/jumpengine.go` returns 17 instructions; the constant `jumpEngineLastInstructionsCheck` is 16.
- **Acceptance check.** Confirm references in both trees before removal. Test the intended context length at 15, 16 and 17 instructions, including whether the current jump counts. Keep any public behavior change separate from cleanup.

## 4. Analysis code

Items C1, C3 to C8, and C11 to C16 are in code that only the work branch has. Items C2, C9, and C10 are also on `main`.

### C1. Table scan crash fixed, vector boundary still open

- **Evidence:** branch only. **Status:** fixed in `2e1c4b2`. Extract the guard and regression test together with `a62b042` in Part 56.
- **Problem:** the branch moved the code check of `processJumpEngineEntry` before the range check of the destination. When a word table ends immediately before `$FFFA`, the old scan read the three vectors as entries, continued at address `$0000` and used the nil result of `OffsetInfo`. On `main`, the range check stops the scan first.
- **Change:** `processJumpEngineEntry` now stops the table when one of the two offsets is nil, before it reads memory. `TestJumpTableScanStopsAfterLastPRGAddress` in `internal/disasm/jumpengine_test.go` fails without the change.
- **Open:** on both trees, the scan marks the interrupt vectors as table entries when a table ends immediately before them. The output stayed correct in the test. Decide if the scan must stop at the vector area. The existing test checks the last two pointers and their targets.
- **Acceptance check.** Add assertions for the agreed ownership at `$FFFA–$FFFF` and preserve binary-mode behavior where vectors may be absent.

### C2. A reference from a jump is used as a call with an inline table

- **Priority:** medium. **Where:** `main` (the function on `main` has no call check also). **Evidence:** reviewer test on the branch.
- **Problem:** `handleJumpEngineCaller` in `internal/jumpengine/jumpengine.go` uses each `BranchFrom` reference. `handleInlineCaller` examines `IsCall()`; `handleJumpEngineCaller` does not. For `jmp engine` with code after it, the bytes after the jump become a word table and a wrong target is decoded. The bytes stay exact.
- **Proposed change:** return from `handleJumpEngineCaller` when the caller is not a call instruction.
- **Acceptance check.** A `jmp` to an inline dispatcher keeps the code after the jump and a real `jsr` still supplies its inline table.

### C3. `handleInlineCaller` changes decoded code to data

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test.
- **Problem:** `canMarkInlineOperands` in `internal/arch/m6502/inline_call.go` rejects offsets that are code or executed. `handleInlineCaller` rejects only offsets with a code hint. A function that is already decoded becomes data when a later inline call uses its bytes as operands.
- **Proposed change:** check the entire operand span before changing records or deleting the continuation. Align the code and execution checks in both functions.
- **Acceptance check.** A two- or three-byte operand overlapping decoded, executed or hinted code leaves the original instruction and continuation intact. A valid unprotected inline call still resumes after its data.

### C4. A view that `fillAliasViews` adds again can replace the merge base

- **Priority:** medium to low. **Where:** branch. **Evidence:** reviewer test of the merger. No real ROM shows it.
- **Problem:** `programMerger.add` (`internal/disasm/merge.go`) calls `setBase` for each program whose view is in the vector window. `fillAliasViews` (`internal/disasm/alias_entries.go`) adds a selected view again. If that view is not the power-on bank, its handlers and code base replace those of the base.
- **Proposed change:** record the key of the base view, and replace the base only for the same key.
- **Acceptance check.** Re-adding a different alias preserves the original handlers and code base. Refreshing the actual base still updates its records.

### C5. `splitLabeledRecords` splits an instruction that has a label on an operand byte

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test of the merger.
- **Problem:** `splitLabeledRecords` (`internal/disasm/banks.go`) does not examine `Code`. `applyLabels` keeps such an instruction and moves the name to a constant. After a split, the hex comment also shows the bytes of the old record.
- **Proposed change:** for a record with `Code`, move the label to `bank.Constants`. Make the comment again after a split.
- **Acceptance check.** An interior operand label becomes a constant and the instruction stays intact. A data record with an interior label still splits and its comment matches the bytes emitted.

### C6. MMC1 reset keeps the counter flags of the caller

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test.
- **Problem:** the reset branch of `internal/mapper/mmc1.go` sets `state.registers[mmc1Count] = 0` directly, so the `unknown` and `inherited` flags of the counter stay. A function that starts with a reset write then still depends on the counter of its caller.
- **Proposed change:** use `state.with(mmc1Count, 0)`, then measure the MMC1 ROMs of the corpus.
- **Acceptance check.** A reset clears both flags on an inherited or unknown counter. A subsequent serial write behaves like a fresh counter and unrelated state remains intact.

### C7. One unknown bank has two `Snapshot` encodings in `simpleModel`

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test.
- **Problem:** the bank latch of `internal/mapper/simple.go` uses two register bytes, but only bit 0 of `unknown` marks it. `Inherit`, `CommonState`, and `Bind` set bit 1 also. `Snapshot` is a map key, so the same knowledge can be two states.
- **Proposed change:** mark the two bytes together.
- **Acceptance check.** Equivalent unknown latches reached through inheritance, joining and binding compare equal as map keys. Distinct known banks stay distinct.

### C8. NES 2.0 submappers that the mapper models ignore

- **Priority:** low. **Where:** branch for the model code. **Evidence:** reviewer test, with the local NESdev wiki copy as the hardware source.
- **Problem:** mapper 1 submapper 5 (fixed 32 KiB PRG) is traced with PRG switching. Mappers 2, 7, and 66 ignore the submappers 1 and 2 that state the bus conflict behavior, and accept higher submappers. `docs/mappers.md` states the two possible bus conflict states only for "legacy headers or submapper 0".
- **Proposed change:** use a fixed model for mapper 1 submapper 5, set the bus conflict state from the submapper as `colorDreamsLayout` does, and reject higher submappers.
- **Acceptance check.** Table-driven mapper tests cover fixed PRG, conflict and no-conflict behavior, legacy ambiguity and unsupported submappers. Update the board matrix to match the tested models.

### C9. The second branch of a complementary pair loses its next instruction

- **Priority:** low. **Where:** `main` (`main` has the same condition in `ProcessOffset`). **Evidence:** reviewer test on the branch.
- **Problem:** for `bne A; beq B`, `ProcessOffset` in `internal/arch/m6502/m6502.go` does not queue the instruction after the second branch. When other code jumps to the second branch, that instruction can execute, but it stays data.
- **Proposed change:** queue the instruction when the second branch is a branch target of other code.
- **Acceptance check.** A direct entry into the second branch preserves its fall-through. A pair reached only through the first branch still suppresses impossible flow. Recheck the rejected Stunt Kids variants in [the quality queue](bank-quality-resume.md#10-open-quality-work).

### C10. `romconfig.Evaluate` joins tokens across spaces

- **Priority:** low. **Where:** `main` (`internal/romconfig` has no branch change). **Evidence:** reviewer test.
- **Problem:** `internal/romconfig/expression.go` removes all spaces first. `Ta ble` evaluates as the symbol `Table`, and `1 2` as `$12`.
- **Proposed change:** remove spaces only next to `+` and `-`.
- **Acceptance check.** Split symbols and numbers fail while spaced arithmetic, compact expressions and valid identifiers resolve as before.

### C11. A mapper write from code in RAM uses the bus-conflict state as a known state

- **Priority:** medium. **Where:** branch. **Evidence:** reviewer test with a full exploration, and read.
- **Problem:** `followWrite` in `internal/arch/m6502/banking.go` marks the second state of `writeStates` as a guess and examines its continuation with `plausibleWriteContinuation`. `ramMapperWrite` in `internal/arch/m6502/banking_ram_control.go` follows each state with the flag of the caller. The two copies of the logic are different.
- **Input:** the cartridge of `TestBusConflictStateIsGuess` (mapper 2), with the bank write copied to RAM at `$0200`. The bank that a bus conflict selects gets a call mark, not a speculative call mark. The static analysis then uses data of the wrong bank as known code. The output still reassembles.
- **Proposed change:** in `ramMapperWrite`, set the speculative flag for each state after the first one, and use the same continuation check as `followWrite`. Then measure the corpus.
- **Acceptance check.** A test with the write in RAM gives the same marks as the test with the write in ROM.

### C12. A function that pulls its return address is not analyzed after two tail jumps from root code

- **Priority:** medium. **Where:** branch. **Evidence:** reviewer test with a full exploration.
- **Problem:** `tailReturnInputs` in `internal/arch/m6502/banking_stack.go` requests the return address from the jumping context each time that context has no return address. `requireValueInputs` (`banking_value_source.go`) then reports a new request also when `depend` changed nothing, and `callFrom` stops.
- **Input:** mapper 2. The reset code at `$C000` jumps to `$E100`, which jumps to `$C100`. The code at `$C100` is `pla; pla; lda #1; sta $10`. The exploration decodes only the first `pla`. With one jump, it decodes all instructions.
- **Proposed change:** return 0 from `tailReturnInputs` when the context of the site already has the request and still has no return address. Then measure the corpus.
- **Acceptance check.** The test with two jumps explores `$C102`.

### C13. `callFrom` uses a summary that the location limit retired

- **Priority:** medium for the crash, with a low probability. **Where:** branch. **Evidence:** reviewer test of the functions with a state made by hand. No ROM run shows it.
- **Problem:** `callFrom` in `internal/arch/m6502/banking.go` keeps `summary` during the `returnTo` calls. At the location limit, `retireAnalyses` (`banking_ram_retire.go`) sets the maps of an obsolete summary to nil. `addBankCaller` (`banking_callers.go`) then writes to a nil map: "assignment to entry in nil map".
- **Proposed change:** stop in `callFrom` when the summary is obsolete after a `returnTo` call.
- **Acceptance check.** The function test returns without a panic and the exploration reports a limited result.

### C14. `followReturn` marks a computed return target that the transfer check rejects

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test of the function.
- **Problem:** `followReturn` in `internal/arch/m6502/banking_stack.go` calls `markFlow` before `jump`. `jump` drops a target that `allowedTransferTarget` rejects, for example one that starts with a KIL opcode, but the speculative mark stays. `ramJump` does the check first.
- **Proposed change:** do the `allowedTransferTarget` check before `markFlow`.
- **Acceptance check.** A rejected KIL target has no speculative mark. A valid computed return still queues its target with the proper confidence.

### C15. The stack-save flag does not reach callers when the exit registers are equal

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test of the functions with a state made by hand.
- **Problem:** `recordReturn` in `internal/arch/m6502/banking.go` returns before `returnStackSave` when the exit registers did not change. A callee that gets `savesStack` on a second path to the same exit does not report it.
- **Proposed change:** call `returnStackSave` before the early return, and add a case with two paths to the same exit to `internal/disasm/wait_loop_test.go`.
- **Acceptance check.** Two paths with identical exit registers propagate the later stack save in either traversal order. A loop without a stack save gains no continuation.

### C16. Dead code, extra work, and a comment in the state model

- **Priority:** low. **Where:** branch. **Evidence:** reviewer search and read.
- The field `mappingTrace.state` (`internal/arch/m6502/banking.go`) is written and not read.
- The condition `!ins.op.Instruction.Unofficial` in `flagValue` (`banking_cpu.go`) is always true, because `apply` returns earlier for unofficial instructions.
- `requireValueInputs` calls `depend` and then `dependRAM`. A request with a CPU input and a RAM input makes one analysis that is obsolete immediately. This costs memory and work only.
- The comment of `mappingExplorer` stated that the exploration has no work limit. Commit `2e1c4b2` corrected the comment to describe `mappingLocationLimit`.
- **Acceptance check.** The remaining removals pass the focused state tests. For a combined CPU and RAM request, demonstrate fewer obsolete analyses with equivalent saved reports before claiming an improvement.

**Checks of the state model that found no defect:** a reviewer compared `flowInstruction.apply` with a small 6502 interpreter on 30000 random programs of official instructions without control flow (registers, flags, carry, branch results, RAM, and stack). The reviewer also composed about 1.78 million call and return sequences through `inheritRegisters`, `composeRegisters`, and `resolve`. Both tests passed. The tests are not in the repository.

## 5. Measurement tool

### E1. `corpus.sh`

- **Priority:** medium. **Where:** branch. **Evidence:** reviewer tests of the script expressions and read. The audit did not run the script.
- **Problem:**
  - `run` returns exit status 0 also when each case failed.
  - `compare` uses the filter on the case keys, and `run` uses it on the case lines. The example filter `'mapper-232|Kirby'` matches four lines in `run` and no key in `compare`, which then reports "compared 0, regressed 0".
  - `run` with a filter that matches no line adds one row with an empty key (`xargs` without `-r`).
  - Only `set -u` is on. `compare` counts tool errors (exit status 2) as regressions. The `mktemp -d` directory stays.
  - A sample that the time limit cut is kept under the name of the full frame count (see [sampling integrity](work-branch-changes.md#104-sampling-integrity)).
- **Proposed change:** use one filter rule, return a status that is not 0 when a case is not `ok`, use `xargs -r`, and remove the temporary directory.
- **Acceptance check.** A fixture with known case lines selects the same keys for run and compare. Empty matches, failed cases, missing reports on either side and partial samples cannot yield a successful comparison. A clean pair succeeds, a measured loss returns 1 and a tool error is distinguishable from that loss. Exercise these cases with a stub probe and temporary directories, then verify cleanup.

### E2. `qualityprobe` reads a damaged report without an error

- **Priority:** low. **Where:** branch. **Evidence:** reviewer test.
- **Problem:** `readJSON` in `internal/cmd/qualityprobe/main.go` stops after the JSON value and does not read the gzip trailer. A report with a wrong CRC, or without its last eight bytes, loads with exit status 0.
- **Proposed change:** require a second decode to return `io.EOF` so the decoder consumes the stream and checks the gzip trailer. Reject additional JSON values.
- **Acceptance check.** Valid samples and reports round-trip. A corrupt CRC, missing trailer, truncated JSON or second value makes the probe return 2 without producing a comparison verdict.

## 6. Tests and documents

### D1. Packages without tests

- **Priority:** low. **Evidence:** the coverage run of the audit.
- `internal/assembler/ca65`, `internal/assembler/retroasm`, `internal/cmd/qualityprobe`, `internal/config`, `internal/instruction`, `internal/offset`, `internal/options`, and `internal/verification` have no test file. The lowest coverage values are `internal/jumpengine` (36.2%), `internal/fileprocessor` (37.1%), and `internal/assembler/asm6` (43.5%). Use A1 for jump-table coverage, A4 for verification, A5 for file processing, B4 for writers and E2 for the probe. These are baseline figures from the audit.
- **Acceptance check.** Each repaired behavior has a regression test in its owning package or an integration test that actually exercises it. Record skipped external checks and refresh coverage with the same workflow.

### D2. Documents

- **Priority:** low. **Evidence:** reviewer comparison of the documents with the code and with the usage text.
- `docs/nes.md` gives `nesasm output.asm -o output.nes`. The verification calls `nesasm` with `-z`.
- `docs/nes.md` and `docs/chip8.md` state that `-nooffsets` removes "file offsets". The usage text and `docs/options.md` state CPU and PPU addresses.
- `docs/options.md` states for `-quality-frames`: "Each input script runs for the requested frame count". The sampling stops after one minute (`internal/pipeline/quality.go`). The measurement branch has the corrected text (see `docs/work-branch-changes.md`, Part 20).
- `CHANGELOG.md` has an empty "Unreleased" section. `-emulate`, `-quality`, and `-quality-frames` are not in it. The changelog guidelines apply at release time.
- The project guide of the shared guidance (`retrodisasm-project.md`) gives the command `make build-all test lint`. The `Makefile` has no `build-all` target since `8e3efb7`; the target is `build`. The guide also names mapper 7 as the only multi-bank mapper. The source of the guide is outside this repository.
- `AGENTS.md` and `.claude/` are not in Git. A worktree, such as the one of this branch, has no copy of them.
- **Acceptance check.** Smoke-test the revised examples with disposable inputs, including B1, B4, B5 and B7. Check the flag descriptions against the target CLI. Track release notes and external guidance separately from in-repository fixes.
