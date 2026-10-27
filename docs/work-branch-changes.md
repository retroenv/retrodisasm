# Work branch changes: `bank-views-emulation`

This file is a plan to move the branch `bank-views-emulation` to `main` in small parts. It does not authorize staging, commits, pushes, rebases, or merges. Run those operations only when the user requests them.

For the quality work checkpoint at `59827e1` and instructions to resume on another PC, see [Banked NES disassembly: resume plan](bank-quality-resume.md). The extraction plan below retains its fixed source at `7a69872`.

## 1. Scope and verified base

| Item | Value |
|------|-------|
| Review date | 2026-10-24 |
| Source branch | `bank-views-emulation` at `7a6987204282261a3ceef4a82b82649ea1390488` |
| Target | local `main` at `7551dcd03e75915a293197029cfe862076f4fa27` (same commit as `origin/main`) |
| Merge base | `7551dcd03e75915a293197029cfe862076f4fa27` (the target) |
| Working tree | Clean at the start of the review (`git status --short` printed nothing) |
| Remote refs | Local refs. No `git fetch` ran. |
| Commits | 67 commits in `main..HEAD`: 64 normal commits and 3 merges of `main` |
| Two-dot diff `main HEAD` | 176 files changed, 22949 insertions, 784 deletions |
| Three-dot diff `main...HEAD` | 176 files changed, 22949 insertions, 784 deletions |

The two counts are equal because the target is an ancestor of the source. The three merge commits only bring `main` changes that the target already has. The source has 139 new files and 37 changed files.

Commit titles do not match merge parts. For example, 39c8daa adds the emulator, the view contract, the quality report, and two CLI options in one commit. The commits 78a941e ("update") and 7a69872 ("fixes") need the patch to classify. Commit 7a69872 changes 90 files and 373 non-blank lines. The lines I read (the first 150) only reformat code: blank lines before `return`, and multi-value assignments split into single assignments. Check the other hunks at extraction. Its hunks follow the part that owns each file. Take the formatting of the final source file.

### Gates on the source branch

On 2026-10-24, on the source tree (`7a69872`, before the three documentation and test edits below): `go build ./...` and `go test -timeout 180s -race ./...` passed for all packages. After the edits, `golangci-lint run` reported 0 issues, `retrogolint` printed nothing, and `go test -race ./internal/emulation` passed. The full test run was not repeated after the edits.

### Probes that ran

Each probe used an extracted copy of a commit in the scratchpad directory. The source branch and its working files did not change. The environment variable `GOPROXY=off` was set. No probe ran `make test` or `make lint`. The gates ran separately on the source branch; see the next paragraph.

| Probe | Setup | Command | Result |
|-------|-------|---------|--------|
| Quality library | `main` plus `internal/quality` from the source | `go vet ./internal/quality`, `go test ./internal/quality` | Passed |
| Emulation package | `main` plus `internal/emulation`, `go.mod`, `go.sum` from the source | `go test ./internal/emulation` | Passed |
| Mapper package | `main` plus `internal/mapper` and `internal/offset/offset.go` from the source | `go test ./internal/mapper` | Passed |
| Mapper package, full build | Same setup | `go build ./...` | Failed in `internal/arch/m6502/banking.go`: `undefined: mapper.Trace` and `unknown field Traces` |
| Mapper without the view contract | Same setup, with `main` versions of `trace.go` and `cdl.go`, and without `view.go` and `view_test.go` | `go build ./...` | Passed |
| Mapper without the view contract, tests | Same setup | `go test ./internal/mapper` | Test build failed in `entry_test.go`, `mmc_test.go` (lines 269-341), and `ram_modes_test.go:31`, which use view types |
| KIL fix | `main` plus `halt_test.go` from the source | `go test ./internal/disasm -run TestDisasmStopsAtKIL` | Failed without the fix and passed with the one-line fix |

A small Go program (`go/types`) listed the references between files of one package. It produced the dependency notes in this plan for `internal/arch/m6502`, `internal/disasm`, and `internal/mapper`. These notes come from reading the source. They do not prove that a part builds alone. Each part must pass its own checks on the target.

File history shows that 18 shared files have interleaved changes. The history changes them for a later part before it finishes the work of an earlier part. The list is in section 7. Extract these files by hunk, not by commit.

## 2. Excluded work

| Item | Reason |
|------|--------|
| The three merge commits of `main` (83dd0a8, b2599ba, d5a84a7) | They bring no change that the target lacks. Do not replay them. |
| The `replace` line for `nesgoemu` in the `go.mod` hunk of 39c8daa | It points to a local path. Commit 0659a98 removed it. The final `go.mod` has none. |
| Commit 7a69872 as a separate change | It reformats code. Fold its formatting into each part. |
| Emulator hints for mappers 9, 10, and 11 | The pinned `nesgoemu` has no catalog entry for them. See the deferred proposals. |

## 3. Merge method and common checks

Use these rules for every part:

1. At the start of the part, recompute the difference from the fixed source commit `7a6987204282261a3ceef4a82b82649ea1390488`.
2. Build the candidate from the current target in an isolated checkout. Keep the source branch and its working files unchanged.
3. Extract by hunk. Adapt the code to the target interfaces. Do not copy a mixed file in full.
4. Run the focused checks of the part. Then run the full project gates once on the complete candidate.
5. Record the tested commit, the dependency versions, the commands, and the results. A passing test on the source branch does not prove that an extracted candidate passes.
6. Merge one approved part at a time. Use the new target as the base of the next part.
7. If a check fails, stop. Repair the candidate before any dependent part.
8. For a documentation-only part, check the text, the references, and `git diff --check`. Do not run Go checks.

Project gates (from the `Makefile`):

| Gate | Command |
|------|---------|
| Build | `make build-all` (`go build ./...`) |
| Tests | `make test` (`go install -buildvcs=false .`, then `go test -timeout 180s -race ./...`) |
| Lint | `make lint` (`golangci-lint run`, then `retrogolint`) |

Cap the memory of test runs that use ROM files. Example: `systemd-run --user --scope -p MemoryMax=8G go test ./...`.

Dependency control:

- The source `go.mod` adds one requirement: `github.com/retroenv/nesgoemu v0.0.0-20261024064131-418c961e69b9`. The `retrogolib` pin does not change.
- The source has no `replace` line and no `go.work` file. Keep it so. Part 2 adds the requirement.
- Run `go mod tidy` in the candidate of Part 2 and check that `go.mod` and `go.sum` match the source.

## 4. Order and dependencies

Each part depends only on parts with a lower number. The order table has no cycle.

| Part | Behavior | Requires | Review risk |
|------|----------|----------|-------------|
| 1 | Quality measurement library | - | Low |
| 2 | Emulation recorder and nesgoemu dependency | - | Low |
| 3 | Stop tracing at KIL opcodes | - | Low |
| 4 | Mapper register-state model | - | Medium |
| 5 | Boards with a PRG latch: mappers 11, 30, 34, and 66 | 4 | Medium |
| 6 | MMC2 and MMC4: mappers 9 and 10 | 4 | Low |
| 7 | Cartridge RAM model | 4, 5 | Medium |
| 8 | Bank-view exploration contract | 4 | High |
| 9 | Bank origin selection | 8 | Medium |
| 10 | Speculative bank exploration | 8 | High |
| 11 | Bank register state in the 6502 flow model | 8, 10, 5 | High |
| 12 | RAM and pointer tracking in bank exploration | 10, 11, 7 | High |
| 13 | Split indirect jump tables | 8 | Medium |
| 14 | Inline call operands | 11, 13 | Medium |
| 15 | RTS dispatch tables | 11, 13 | Medium |
| 16 | Indirect calls, split-table callers, and RAM callbacks | 12, 13, 14, 15 | High |
| 17 | Find jump tables before function entries | 16 | Low |
| 18 | Executed-code retention and operand labels | 10, 12 | High |
| 19 | The `-emulate` option | 2, 9, 18 | Medium |
| 20 | The `-quality` and `-quality-frames` options | 1, 2, 18 | Medium |
| 21 | Documentation and final audit | all | Low |

Parts 1, 2, 3, and 4 have no dependency. They can merge in any order. Part 13 has no dependency in the file graph (`split_table.go` references only `m6502.go`). It follows Part 8 because its pipeline test uses the banked output. Check this at extraction.

## 5. How to use the file lists

Each part has a table with three columns:

- **File**: the path in the source commit. Every path exists there.
- **Change**: "New file" means that the part adds the whole file. "Hunks" means that the part takes only some hunks of a file. "Shared with parts" lists the other parts that take hunks of the same file.
- **Source commits**: the commits that touch the file for this part. A commit can touch hunks of several parts. Read the patch.

A new file can have hunks in later parts. The first part that owns the file adds its final text. Later parts add nothing if the first part already took the final text. If the first part cannot compile with the final text, take the version of the commit that matches the part.

"Add on target" means that the row needs new work on the target. The source has no ready patch for it.

Read-only commands (the source commit is fixed):

```sh
git diff 7551dcd..7a69872 -- <path>                  # all changes of one file
git log --reverse --format="%h %s" 7551dcd..7a69872 -- <path>   # commits that touch the file
git show <commit> -- <path>                                # one commit, one file
git show 7a69872:<path>                                   # final text of a file
git diff --stat 7551dcd..7a69872                                # file and line counts
```

## 6. Parts

### Phase 1: Independent additions

#### Part 1: Quality measurement library

| File | Change | Source commits |
|------|--------|----------------|
| `internal/quality/compare.go` | New file: Comparison records location changes | bf0a4f3, d81ad58, 2f79ee2, 5a99529, 6c373a4 |
| `internal/quality/flow.go` | New file: inconsistentFlowPrefix returns the bytes through the last transfer that targets an operand in the candidate | 664c2b3 |
| `internal/quality/missed.go` | New file | 5a99529 |
| `internal/quality/overlap.go` | New file: rawOverlapStarts requires two sampled opcodes and a split output record | 664c2b3 |
| `internal/quality/physical.go` | New file | 5a99529 |
| `internal/quality/quality.go` | New file: Package quality measures heuristic signals and sampled execution coverage of a disassembled NES program | 39c8daa, bf0a4f3, d81ad58, 664c2b3, 2f79ee2, 5a99529, 6c373a4 |
| `internal/quality/sample.go` | New file: Sample contains executed opcode and operand locations in physical PRG ROM | bf0a4f3, 664c2b3, 2f79ee2, 5a99529, 6c373a4 |
| `internal/quality/views.go` | New file: CodeView identifies a traced start at one CPU address | 6c373a4 |
| `internal/quality/indirect_test.go`<br>`internal/quality/quality_test.go`<br>`internal/quality/review_test.go`<br>`internal/quality/sample_test.go`<br>`internal/quality/views_test.go` | New test files | 6c373a4, 39c8daa, bf0a4f3, d81ad58, 664c2b3, 2f79ee2, 5a99529 |

Add the package `internal/quality`. It counts suspicious instructions: BRK, decimal mode, unofficial opcodes, hardware accesses that no register allows, ROM writes, bad branch targets, and code written as data. It scans data for possible missed code. It measures coverage against an execution sample and compares two measurements. The package imports only `program`. It has no flags and no caller. Do not add the CLI here. Part 20 adds the CLI.

**Focused check.**

```sh
go vet ./internal/quality
go test ./internal/quality
```

**Exit condition.** The package builds and its tests pass. No file outside `internal/quality` changes. No other package imports it.

#### Part 2: Emulation recorder and nesgoemu dependency

| File | Change | Source commits |
|------|--------|----------------|
| `go.mod` | Hunks | 39c8daa, 0659a98, c1f70de, 92ac6f9 |
| `go.sum` | Hunks | 39c8daa, 0659a98, c1f70de, 92ac6f9 |
| `internal/emulation/emulation.go` | New file: Package emulation runs a NES program in an emulator and records where its code starts in each PRG mapping | 39c8daa, 0659a98, d81ad58 |
| `internal/emulation/emulation_test.go` | New test files | 39c8daa, 0659a98, c1f70de, 2dcfde3, d81ad58 |

Add the package `internal/emulation`. It runs a NES program in `nesgoemu` for a number of frames with four input scripts. It records the executed opcodes, the executed operands, and the CPU windows where each run changed the PRG mapping. Add the `nesgoemu` requirement to `go.mod`. The source branch pins `v0.0.0-20261024064131-418c961e69b9` and has no `replace` line. Commit 39c8daa added a local `replace` line and commit 0659a98 removed it. Do not copy the `go.mod` hunk of 39c8daa.

**Focused check.**

```sh
go mod tidy && git diff --exit-code go.mod go.sum   # compare with the source files
go test ./internal/emulation
```

**Exit condition.** The package tests pass. `go.mod` has the pinned requirement and no `replace` line. `go.sum` has the two added lines. No other package imports `emulation` yet.

#### Part 3: Stop tracing at KIL opcodes

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/m6502.go` | Hunks (shared with parts 8, 10, 15, 16, 18) | 8d82c00 |
| `internal/disasm/halt_test.go` | New test files | 8d82c00 |

Stop the code trace after a KIL (jam) opcode. The change is one condition in `Arch6502.ProcessOffset`. The old `retrogolib` metadata omits KIL from `NotExecutingFollowingOpcodeInstructions`. The test has 48 cases: 12 opcodes, banked or not, with and without a separate branch.

**Focused check.**

```sh
go build ./...
go test ./internal/disasm -run '^(TestDisasmStopsAtKIL)$'
```

**Exit condition.** The new test fails on the target without the fix and passes with it. No other behavior changes.

### Phase 2: Mapper models

#### Part 4: Mapper register-state model

| File | Change | Source commits |
|------|--------|----------------|
| `internal/mapper/layout.go` | Hunks (shared with parts 5, 7, 8, 10, 11) | 39c8daa, 7e63dce, ace467a |
| `internal/mapper/mapper.go` | Hunks (shared with parts 7) | 39c8daa |
| `internal/mapper/mmc1.go` | Hunks (shared with parts 5, 7) | 39c8daa, e17fe95, ace467a |
| `internal/mapper/mmc3.go` | Hunks (shared with parts 5, 7) | 39c8daa, e17fe95, ace467a |
| `internal/mapper/model.go` | Hunks (shared with parts 5, 6, 7) | 39c8daa, e17fe95, ace467a |
| `internal/mapper/processor.go` | Hunks | 39c8daa |
| `internal/mapper/simple.go` | Hunks (shared with parts 5) | 39c8daa, e17fe95, ace467a |
| `internal/mapper/bank_dependencies_test.go`<br>`internal/mapper/resolve_test.go`<br>`internal/mapper/windows_test.go` | New test files | ace467a, 7e63dce, e17fe95 |
| `internal/mapper/mmc_test.go` | Test hunks for this part | 39c8daa |

Extend the `mapper` package so that a register can be unknown, inherited from the caller, bound to the value of one caller, or guessed. Add power-on state, state joins (`Widen`), `Inherit`, `Compose`, `Bind`, `ResolveState`, `ResolveGuess`, `ResolveBound`, `CommonState`, and read-dependency queries. Change the model interface to return `windowSet` values and to report bank registers, write reads, and read registers. This removes allocations from ROM reads. Map windows that unknown registers select to a void bank, so that references to them print as numbers. Change only the mapper package. Do not remove `Trace` here. Part 8 removes it.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestReadDependenciesMatchBankEnumeration|TestReadDependenciesDoNotAllocate|TestRAMAndIOHaveNoPRGBankDependencies|TestReadSnapshotDoesNotAllocate)$'
```

**Exit condition.** The whole module builds. Existing tests of the target pass unchanged. The new mapper tests pass. No package outside `internal/mapper` and `internal/offset` changes.

#### Part 5: Boards with a PRG latch: mappers 11, 30, 34, and 66

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 6, 11, 12, 13, 14, 15, 16, 18) | 3c9f396, 30b09ed, 2dcfde3 |
| `internal/mapper/bnrom.go` | New file: nina001 maps the PRG latch at $7FFD | 0044aba |
| `internal/mapper/layout.go` | Hunks (shared with parts 4, 7, 8, 10, 11) | 30b09ed |
| `internal/mapper/mmc1.go` | Hunks (shared with parts 4, 7) | 30b09ed |
| `internal/mapper/mmc3.go` | Hunks (shared with parts 4, 7) | 30b09ed |
| `internal/mapper/model.go` | Hunks (shared with parts 4, 6, 7) | 3c9f396, 30b09ed, 2dcfde3, 0044aba |
| `internal/mapper/simple.go` | Hunks (shared with parts 4) | 3c9f396, 30b09ed, 2dcfde3 |
| `internal/mapper/unrom512.go` | New file: unrom512Layout models the PRG latch | 2dcfde3 |
| `internal/mapper/bnrom_test.go`<br>`internal/mapper/colordreams_test.go`<br>`internal/mapper/gxrom_test.go`<br>`internal/mapper/unrom512_test.go` | New test files | 0044aba, 30b09ed, 3c9f396, 2dcfde3 |

Add PRG models for Color Dreams (11), UNROM-512 (30), BNROM and NINA-001/002 (34), and GxROM (66). Add the three-state bus-conflict rule (unknown, none, AND). Add `bankMask`, `bankShift`, and `registerStart` to `simpleModel`. Reject unsupported submappers and unsupported PRG sizes with an error. Add the rows and the board paragraphs of `docs/mappers.md`. The pipeline tests of these boards (`colordreams_test.go`, `unrom512_test.go`) run the full exploration. Part 8 lists them. Add on target: check that each passes there. If one fails, move it to the first part where it passes.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper
```

**Exit condition.** The new mapper tests pass. Each board rejects the PRG sizes and submappers that the documentation lists. The whole module builds.

#### Part 6: MMC2 and MMC4: mappers 9 and 10

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 11, 12, 13, 14, 15, 16, 18) | 659682a |
| `internal/mapper/mmc2.go` | New file: mmc2 models MMC2 and MMC4 PRG banks | 659682a, e17fe95, ace467a, 30b09ed |
| `internal/mapper/model.go` | Hunks (shared with parts 4, 5, 7) | 659682a |
| `internal/mapper/mmc2_test.go` | New test files | 659682a, 30b09ed |

Add the PRG model `mmc2` for MMC2 (8 KiB switchable) and MMC4 (16 KiB switchable). The bank register is unknown at power-on. The fixed banks stay readable for vector analysis. Raise the size limit for mapper 9 to 128 KiB.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestMMC2AndMMC4Mappings|TestMMC2AndMMC4Writes|TestMMC2AndMMC4UnknownBank|TestMMC2AndMMC4Sizes)$'
```

**Exit condition.** The new mapper tests pass. The whole module builds.

#### Part 7: Cartridge RAM model

| File | Change | Source commits |
|------|--------|----------------|
| `internal/mapper/layout.go` | Hunks (shared with parts 4, 5, 8, 10, 11) | 8cbae76, 8ea317f |
| `internal/mapper/mapper.go` | Hunks (shared with parts 4) | 8cbae76 |
| `internal/mapper/mmc1.go` | Hunks (shared with parts 4, 5) | 8cbae76 |
| `internal/mapper/mmc3.go` | Hunks (shared with parts 4, 5) | 8cbae76 |
| `internal/mapper/model.go` | Hunks (shared with parts 4, 5, 6) | 8cbae76 |
| `internal/mapper/ram.go` | New file: RAMAccess describes the access to a RAM address in one mapper state | 8cbae76, 0044aba |
| `internal/mapper/ram_modes.go` | New file: GuessedRAMModes returns the RAM controls that the program did not set | 8ea317f |
| `internal/mapper/ram_test.go` | New test files | 8cbae76 |

Add `Mapper.RAM`, which reports a physical RAM offset and the read and write permission for a CPU address. Internal RAM uses offsets $0000-$07FF. One unbanked cartridge RAM chip of up to 8 KiB follows. MMC1 and MMC3 RAM enable and protect registers set the permission. Add `GuessRAMModes`, `RAMModes`, `UnknownRAMModes`, and `WithRAMModes`. Add the SNROM flag to `mmc1`. The NINA model keeps RAM at $7FFD-$7FFF.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestRAMPermissions|TestMMC1RAMEnableDoesNotChangePRGBank|TestSNROMRAMEnableUsesCHRRegisters|TestCartridgeRAMSizeAndMirrors)$'
```

**Exit condition.** The new RAM tests pass. `ram_modes_test.go` uses view types, so Part 8 owns it. The whole module builds.

### Phase 3: Bank views

#### Part 8: Bank-view exploration contract

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 9, 10, 11, 12, 14, 15) | 39c8daa |
| `internal/arch/m6502/banking_cpu.go` | Hunks (shared with parts 11, 12, 16) | 39c8daa |
| `internal/arch/m6502/m6502.go` | Hunks (shared with parts 3, 10, 15, 16, 18) | 39c8daa |
| `internal/arch/m6502/parser.go` | Hunks (shared with parts 10, 12, 18) | 39c8daa |
| `internal/arch/m6502/vectors.go` | Hunks | 39c8daa |
| `internal/disasm/banks.go` | Hunks (shared with parts 9, 10, 12, 18) | 39c8daa |
| `internal/disasm/disasm.go` | Hunks (shared with parts 10, 12, 16, 18) | 39c8daa |
| `internal/disasm/merge.go` | New file: bankLabel holds the names that an analysis set at one offset of a bank | 39c8daa |
| `internal/disasm/parser.go` | Hunks (shared with parts 10, 12, 16, 18) | 39c8daa |
| `internal/mapper/cdl.go` | Hunks | 39c8daa |
| `internal/mapper/layout.go` | Hunks (shared with parts 4, 5, 7, 10, 11) | 39c8daa |
| `internal/mapper/trace.go` | Hunks (shared with parts 10, 12) | 39c8daa |
| `internal/mapper/view.go` | New file: View is the code of one physical bank at one CPU origin | 39c8daa |
| `internal/vars/vars.go` | Hunks (shared with parts 10) | 39c8daa |
| `internal/disasm/merge_test.go`<br>`internal/mapper/ram_modes_test.go`<br>`internal/mapper/view_test.go`<br>`internal/pipeline/colordreams_test.go`<br>`internal/pipeline/mmc2_test.go`<br>`internal/pipeline/unrom512_test.go` | New test files | 39c8daa, 8ea317f, 4db5d9f, f8a1235, 12de540, d68644e, 3566dcf, 30b09ed, 659682a, 2dcfde3 |
| `internal/arch/m6502/banking_cpu_test.go`<br>`internal/arch/m6502/banking_test.go`<br>`internal/disasm/banks_test.go`<br>`internal/disasm/disasm_test.go`<br>`internal/mapper/mmc_test.go`<br>`internal/pipeline/banks_test.go`<br>`internal/vars/vars_test.go` | Test hunks for this part | 39c8daa |

Replace `mapper.Trace` with views. A view is the code of one physical bank at one CPU origin. The exploration returns `Views` and `Stops`. A view maps another CPU window only when all explored states agree on it. The mapper adds `ViewKey`, `ApplyViewCodeDataLog`, `Mapping.Physical`, `Mapping.Mapped`, and `Mapping.Changed`. `Arch6502.ExploreMappings` returns views, and `Arch6502.NewTrace` marks the new analysis as a view analysis (`exploredEntries`). `disasm/banks.go` analyzes each view and `merge.go` merges the views into one program. Calls that return into another bank stop the old continuation. `vars` skips references to unmapped addresses (`IsMapped`). This part changes the output of existing cases. Three expectations in `internal/pipeline/banks_test.go` change: (1) a `jsr` in a fixed bank whose target differs per mapping stays code with a CPU address operand, where the test on `main` expects `CodeAsData`; (2) MMC3 bank registers are undefined at power-on, so the boundary jump-table cartridge sets them first; (3) an MMC1 bank keeps the origin where its code runs. Review these three hunks with care. Do not add emulation hints, origin selection, or speculative exploration here.

**Pipeline tests added here (Add on target).** `internal/pipeline/mmc2_test.go`, `colordreams_test.go`, and `unrom512_test.go` come from commits of Parts 5 and 6, and they run the full exploration. Run each on the candidate. If one fails, move it to the first later part where it passes.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestRAMModesPreservePermissionsAndROMState|TestRAMModesKeepKnownControls|TestSNROMRAMModesUseRequiredCHRControls|TestResolvedUnknownBanksRemainGuesses|TestCallStateKeepsBankGuesses|TestBoundReadRegisters|TestViewHandlersRequireKnownBanks|TestSpeculativeViewEntriesKeepStrongerEvidence|TestGuessedViewEntriesCanBecomeKnown|TestResolveBoundMarksUnknownCallerBanksAsGuesses|TestForgetGuessesKeepsCallerRegister|TestWidenKeepsCallerRegister)$'
go test ./internal/pipeline -run '^(TestColorDreamsBankSwitchOutput|TestColorDreamsSubmapperBankSwitch|TestMMC2AndMMC4BankSwitchOutput|TestUNROM512BankSwitchOutput)$'
# internal/disasm/merge_test.go also has test functions for parts 9, 18: select the functions that match the hunks of this part
```

Run the full `./internal/pipeline` tests. They exercise the output of every assembler.

**Exit condition.** The module builds. `go test ./...` passes on the target with the three changed expectations. The reassembly checks of the pipeline tests pass.

#### Part 9: Bank origin selection

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 8, 10, 11, 12, 14, 15) | 0543852, c225ff8 |
| `internal/disasm/banks.go` | Hunks (shared with parts 8, 10, 12, 18) | 0543852, c225ff8 |
| `internal/disasm/merge.go` | Hunks (shared with parts 8, 18) | 0543852, c225ff8 |
| `internal/mapper/view.go` | Hunks (shared with parts 8, 10, 12) | 0543852, c225ff8 |
| `internal/disasm/entries_test.go` | New test files | c225ff8 |
| `internal/arch/m6502/banking_test.go`<br>`internal/disasm/merge_test.go`<br>`internal/mapper/mmc_test.go` | Test hunks for this part | 0543852, c225ff8 |

Choose the CPU origin of a bank from known code and the power-on vectors, so that a bank is not traced at an origin where the program never runs it. Keep guessed swap modes out of MMC3 exploration. The hunks of c225ff8 that prefer emulated origins use `ExplorationHints.Emulated`. Part 19 adds those hunks.

**Focused check.**

```sh
go build ./...
# internal/disasm/entries_test.go also has test functions for parts 12: select the functions that match the hunks of this part
# the tests for this part are hunks of shared test files: run the tests of the touched packages
go test ./internal/arch/m6502 ./internal/disasm ./internal/mapper ./internal/pipeline
```

**Exit condition.** The module builds. The origin tests in `banking_test.go`, `mmc_test.go`, and `merge_test.go` pass. The MMC1 mode-change output keeps its origin.

#### Part 10: Speculative bank exploration

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 8, 9, 11, 12, 14, 15) | 4db5d9f, f8a1235, 10f1670, ab7beef, d68644e, 4f8b9a5 |
| `internal/arch/m6502/m6502.go` | Hunks (shared with parts 3, 8, 15, 16, 18) | f8a1235, d68644e |
| `internal/arch/m6502/parser.go` | Hunks (shared with parts 8, 12, 18) | d68644e |
| `internal/disasm/banks.go` | Hunks (shared with parts 8, 9, 12, 18) | 10f1670, d68644e, 4f8b9a5, 8ea317f, 78a941e |
| `internal/disasm/code.go` | Hunks | 3e8383e, 8ea317f |
| `internal/disasm/conditional_branch.go` | New file: branchOperandExpression keeps a traced instruction intact when an unexplored target is in its operand | 8ea317f, 78a941e |
| `internal/disasm/disasm.go` | Hunks (shared with parts 8, 12, 16, 18) | 10f1670, d68644e, 8ea317f, 78a941e |
| `internal/disasm/parser.go` | Hunks (shared with parts 8, 12, 16, 18) | 10f1670, d68644e, 4f8b9a5, 8ea317f, 78a941e |
| `internal/disasm/speculative_operand.go` | New file: reclaimSpeculativeOperands gives sequential code priority over an isolated speculative seed | 8ea317f |
| `internal/mapper/layout.go` | Hunks (shared with parts 4, 5, 7, 8, 11) | 4db5d9f, f8a1235 |
| `internal/mapper/trace.go` | Hunks (shared with parts 8, 12) | 10f1670 |
| `internal/mapper/view.go` | Hunks (shared with parts 8, 9, 12) | 4db5d9f, f8a1235, d68644e |
| `internal/offset/offset.go` | Hunks | 3e8383e |
| `internal/vars/vars.go` | Hunks (shared with parts 8) | 8ea317f |
| `internal/arch/m6502/banking_obsolete_test.go`<br>`internal/arch/m6502/banking_return_test.go`<br>`internal/arch/m6502/plausible_test.go`<br>`internal/arch/m6502/returns_test.go`<br>`internal/disasm/branch_reference_test.go`<br>`internal/disasm/conditional_branch_test.go`<br>`internal/disasm/speculative_flow_test.go`<br>`internal/disasm/speculative_operand_test.go`<br>`internal/disasm/unexplored_call_test.go`<br>`internal/pipeline/banking_return_test.go` | New test files | 4f8b9a5, ab7beef, 4db5d9f, f8a1235, 10f1670, 3e8383e, 8ea317f, 78a941e, d68644e |
| `internal/arch/m6502/banking_test.go`<br>`internal/disasm/banks_test.go`<br>`internal/vars/vars_test.go` | Test hunks for this part | f8a1235, d68644e, 10f1670, 8ea317f |

Mark paths that depend on a guessed bank register as speculative. Constrain the exploration of guessed banks with a bounded code check. Keep calls and branches in the bank where they run. Validate the return bank after a guessed call. Rank known code above speculative entries, and keep earlier guesses only to fill gaps. In the output stage, `conditional_branch.go` keeps a traced instruction intact when an unexplored target lies in its operand. `speculative_operand.go` gives sequential code priority over an isolated speculative seed. `code.go` names branch destinations through `branchDestinationName`, and the `Table` flag of `BankReference` keeps a table reference from replacing a code operand. `vars.RemoveReferences` drops the references of an instruction that becomes an operand or data.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestExploreReturnFromGuessedBank|TestInlineReturnUsesCallBank)$'
go test ./internal/disasm -run '^(TestTableReferenceDoesNotReplaceInstructionOperand|TestConditionalTargetOutsideExploredPath|TestConditionalTargetKeepsExploredOperand|TestConditionalTargetFromGuessedCodeStaysUnexplored|TestSpeculativeRAMBranchKeepsAlternativePath|TestConditionalTargetUsesPhysicalCodeAtAnotherOrigin|TestSequentialCodeReplacesUnreferencedSpeculativeSeed|TestExecutedSpeculativeSeedKeepsOverlap|TestUnexploredCallKeepsSequentialOperand|TestSpeculativeCallsWaitForOtherSeeds)$'
go test ./internal/pipeline -run '^(TestGuessedReturnDoesNotSplitInstruction|TestSpeculativeBranchIntoOperandOutput)$'
# internal/arch/m6502/banking_obsolete_test.go also has test functions for parts 12: select the functions that match the hunks of this part
# internal/arch/m6502/plausible_test.go also has test functions for parts 11: select the functions that match the hunks of this part
# internal/arch/m6502/returns_test.go also has test functions for parts 11: select the functions that match the hunks of this part
# internal/disasm/speculative_flow_test.go also has test functions for parts 12, 18: select the functions that match the hunks of this part
```

**Exit condition.** The module builds. The speculative flow tests pass. Output of banked ROMs reassembles in the pipeline tests.

### Phase 4: 6502 flow model

#### Part 11: Bank register state in the 6502 flow model

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 12, 13, 14, 15, 16, 18) | bfbe048, 12de540, 733a1df, 10ac520 |
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 8, 9, 10, 12, 14, 15) | bfbe048, 12de540, 10ac520, c242145, 8ea317f |
| `internal/arch/m6502/banking_carry.go` | New file: shiftCarry reads the bit that a shift or rotation moves into carry | bfbe048, 10ac520 |
| `internal/arch/m6502/banking_cpu.go` | Hunks (shared with parts 8, 12, 16) | bfbe048, 733a1df, 10ac520, 8ea317f |
| `internal/arch/m6502/banking_ram.go` | New file: ramConstants keeps the values of CPU and cartridge RAM bytes | bfbe048 |
| `internal/arch/m6502/banking_stack.go` | New file: stackConstants holds up to eight local saves | 733a1df, c242145, 8ea317f |
| `internal/mapper/layout.go` | Hunks (shared with parts 4, 5, 7, 8, 10) | 12de540 |
| `internal/arch/m6502/banking_carry_test.go`<br>`internal/arch/m6502/banking_inherit_test.go`<br>`internal/arch/m6502/banking_pointer_probe_test.go`<br>`internal/arch/m6502/banking_ram_test.go`<br>`internal/arch/m6502/banking_stack_test.go`<br>`internal/pipeline/conditional_branch_test.go`<br>`internal/pipeline/gxrom_test.go`<br>`internal/pipeline/stack_bank_test.go` | New test files | bfbe048, 10ac520, 12de540, 4f8b9a5, 8ea317f, 733a1df, 3c9f396 |
| `internal/arch/m6502/banking_cpu_test.go`<br>`internal/arch/m6502/plausible_test.go`<br>`internal/arch/m6502/returns_test.go` | Test hunks for this part | bfbe048, 733a1df, 10ac520, 12de540 |

Extend the abstract CPU in `banking_cpu.go` so that bank switches follow zero-page constants. Functions keep the bank registers of the caller until a mapper write changes them. When a state join removes a bank value, the analysis requests the value from the callers again. Add known-carry arithmetic for `ADC`, `SBC`, `ROL`, `ROR`, and the `BCC` and `BCS` branch choice. Add up to eight local stack saves so that `PHA` and `PLA` keep a bank number. Track the return address of inline-call operands.

**Pipeline test added here (Add on target).** `internal/pipeline/gxrom_test.go` starts in 3c9f396 (Part 5). Its final form needs the zero-page constants of bfbe048. Add the final file in this part.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestPlausibleIndirectJumpPointer)$'
go test ./internal/pipeline -run '^(TestUnexploredOperandBranchRoundTrip|TestGxROMBankSwitchOutput|TestGxROMZeroPageBankAndJump|TestStackSavedBankSelectionOutput)$'
# internal/arch/m6502/banking_carry_test.go also has test functions for parts 12: select the functions that match the hunks of this part
# internal/arch/m6502/banking_inherit_test.go also has test functions for parts 12: select the functions that match the hunks of this part
# internal/arch/m6502/banking_ram_test.go also has test functions for parts 12: select the functions that match the hunks of this part
# internal/arch/m6502/banking_stack_test.go also has test functions for parts 15: select the functions that match the hunks of this part
```

**Exit condition.** The module builds. The carry, stack, inherit, and zero-page tests pass. The GxROM pipeline test passes.

#### Part 12: RAM and pointer tracking in bank exploration

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 13, 14, 15, 16, 18) | a455ea7, 8afd2be, 8cbae76, 26ce8ba, fcb557f, 2ecfc6b, bfff5ec |
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 8, 9, 10, 11, 14, 15) | a455ea7, fa79960, e70aa75, 3e8383e, 0bfc790, 3566dcf, 8afd2be, 8cbae76, fcb557f, 2ecfc6b, 0044aba, 78a941e |
| `internal/arch/m6502/banking_branch.go` | New file: forwardLoopExit checks for a pointer copy after a forward loop exit | fcb557f, 2ecfc6b |
| `internal/arch/m6502/banking_branch_paths.go` | New file: branchPath identifies a pointer selection | 2ecfc6b |
| `internal/arch/m6502/banking_callers.go` | New file: bankCaller identifies the values that a caller supplies to a bank request | 8afd2be, fcb557f |
| `internal/arch/m6502/banking_cpu.go` | Hunks (shared with parts 8, 11, 16) | a455ea7, cc36663, fa79960, 0bfc790, 8afd2be, 8cbae76, bfff5ec, 78a941e |
| `internal/arch/m6502/banking_cpu_equal.go` | New file: resolveEqualValues supplies bits that are known in an equal register | 78a941e |
| `internal/arch/m6502/banking_indexed_mapper.go` | New file: followIndexedMapperWrite checks each possible index when the address range includes a mapper register | 78a941e |
| `internal/arch/m6502/banking_input_variants.go` | New file: widenCPUInputs bounds combinations of requested CPU input values | 8cbae76 |
| `internal/arch/m6502/banking_loop.go` | New file: followCopyLoop finishes a short loop before the normal merge loses its index | e70aa75, 3e8383e, 8cbae76 |
| `internal/arch/m6502/banking_memory.go` | New file: unknownRAMWrite clears all addresses that an unknown index can reach | 8cbae76 |
| `internal/arch/m6502/banking_poll.go` | New file: pollingLoopRegisters clears a RAM value that a loop repeatedly reads | 0bfc790, 8cbae76, 8ea317f |
| `internal/arch/m6502/banking_ram.go` | Hunks (shared with parts 11) | a455ea7, cc36663, fa79960, 3e8383e, 0bfc790, b073b1b, 8afd2be, 8cbae76, bfff5ec, 0044aba |
| `internal/arch/m6502/banking_ram_inputs.go` | New file: currentInputs excludes analyses that a new input set has replaced | 3e8383e, 0bfc790, 8afd2be, 8cbae76, 8ea317f |
| `internal/arch/m6502/banking_ram_modes.go` | New file: deferRAMModes keeps the original root and also permits observed RAM control states | 8ea317f |
| `internal/arch/m6502/banking_ram_retire.go` | New file: functionCallers returns each current caller once, in discovery order | 8afd2be, 8cbae76, 2ecfc6b, a99f7b5 |
| `internal/arch/m6502/banking_ram_set.go` | New file: ramInputs identifies RAM bytes | 8cbae76 |
| `internal/arch/m6502/banking_ram_values.go` | New file: ramValues shares equal blocks between analysis states | 8afd2be, 8cbae76 |
| `internal/arch/m6502/banking_stack.go` | Hunks (shared with parts 11, 15) | 8afd2be |
| `internal/arch/m6502/parser.go` | Hunks (shared with parts 8, 10, 18) | 0044aba |
| `internal/disasm/banks.go` | Hunks (shared with parts 8, 9, 10, 18) | 3e8383e, 0bfc790, 3566dcf, 8afd2be, 26ce8ba, bfff5ec |
| `internal/disasm/banks_entries.go` | New file: retainEntries keeps entries from earlier rounds of the same view | 3e8383e, 3566dcf, bfff5ec |
| `internal/disasm/disasm.go` | Hunks (shared with parts 8, 10, 16, 18) | 3e8383e, 8afd2be, bfff5ec |
| `internal/disasm/parser.go` | Hunks (shared with parts 8, 10, 16, 18) | 3e8383e, 8afd2be, bfff5ec |
| `internal/mapper/trace.go` | Hunks (shared with parts 8, 10) | 8afd2be |
| `internal/mapper/view.go` | Hunks (shared with parts 8, 9, 10) | 3e8383e, 3566dcf, 8afd2be, 26ce8ba, bfff5ec |
| `internal/arch/m6502/banking_branch_paths_test.go`<br>`internal/arch/m6502/banking_branch_test.go`<br>`internal/arch/m6502/banking_callers_test.go`<br>`internal/arch/m6502/banking_cpu_equal_test.go`<br>`internal/arch/m6502/banking_deferred_entry_test.go`<br>`internal/arch/m6502/banking_indexed_mapper_test.go`<br>`internal/arch/m6502/banking_indexed_ram_test.go`<br>`internal/arch/m6502/banking_indirect_test.go`<br>`internal/arch/m6502/banking_input_variants_test.go`<br>`internal/arch/m6502/banking_loop_test.go`<br>`internal/arch/m6502/banking_memory_test.go`<br>`internal/arch/m6502/banking_nina_test.go`<br>`internal/arch/m6502/banking_poll_test.go`<br>`internal/arch/m6502/banking_provenance_test.go`<br>`internal/arch/m6502/banking_ram_calls_test.go`<br>`internal/arch/m6502/banking_ram_inherit_test.go`<br>`internal/arch/m6502/banking_ram_inputs_test.go`<br>`internal/arch/m6502/banking_ram_modes_test.go`<br>`internal/arch/m6502/banking_ram_modify_test.go`<br>`internal/arch/m6502/banking_speculative_target_test.go`<br>`internal/arch/m6502/banking_vectors_test.go`<br>`internal/arch/m6502/banking_zero_page_test.go`<br>`internal/disasm/banks_entries_test.go`<br>`internal/disasm/banks_provenance_test.go`<br>`internal/mapper/entry_test.go`<br>`internal/pipeline/banking_ram_test.go`<br>`internal/pipeline/indirect_bank_test.go` | New test files | 2ecfc6b, fcb557f, 8afd2be, 8cbae76, 78a941e, 0bfc790, b073b1b, a455ea7, cc36663, e70aa75, 0044aba, 8ea317f, 3e8383e, fa79960, bfff5ec, 3566dcf, 26ce8ba |
| `internal/arch/m6502/banking_carry_test.go`<br>`internal/arch/m6502/banking_cpu_test.go`<br>`internal/arch/m6502/banking_inherit_test.go`<br>`internal/arch/m6502/banking_obsolete_test.go`<br>`internal/arch/m6502/banking_ram_test.go`<br>`internal/disasm/entries_test.go`<br>`internal/disasm/speculative_flow_test.go` | Test hunks for this part | bfff5ec, cc36663, 78a941e, 8afd2be, 8cbae76, a99f7b5, 26ce8ba, 0bfc790, 3566dcf |

Track all 2 KiB of CPU RAM and one cartridge RAM chip across banked calls. Use known pointers and indexes for `(zero-page,X)` and `(zero-page),Y` accesses. A function requests the caller RAM values that it needs. Its return supplies the values that it wrote. Equal memory blocks share storage. Track memory `INC`, `DEC`, `ASL`, `LSR`, `ROL`, and `ROR`. Keep up to eight analyses of one function for different input combinations. Keep an indexed pointer through copy loops and forward loop exits, with up to 16 index values for each loop origin. Release obsolete caller snapshots. Decode vector handlers before additional entries, and clear unrelated caller banks from static entries. Check each possible index for an indexed mapper write.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502
go test ./internal/disasm -run '^(TestMappingRoundKeepsKnownEntries|TestRetainedEntriesFillGapsWithoutSplittingCode|TestMappingRoundKeepsKnownHandlers|TestMappingRoundKeepsSpeculativePriority|TestEarlierSpeculativeEntryKeepsStrongInstructions|TestEarlierGuessFollowsCurrentSpeculativeCode|TestEarlierGuessDoesNotSeedNewExploration)$'
go test ./internal/mapper -run '^(TestEntryStateKeepsRequiredBindings)$'
go test ./internal/pipeline -run '^(TestBankPointerFromCallerRegisters|TestCopiedBankPointerOutput|TestCallerRAMBankInputsOutput|TestIndirectBankSelectionOutput)$'
# internal/disasm/banks_provenance_test.go also has test functions for parts 18: select the functions that match the hunks of this part
```

Run `go test ./internal/arch/m6502 ./internal/disasm ./internal/pipeline` once for the complete part.

**Exit condition.** The module builds. All tests of the listed files pass. The part adds no unused code that `golangci-lint` rejects.

### Phase 5: Dispatch discovery

#### Part 13: Split indirect jump tables

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 12, 14, 15, 16, 18) | 78ad449 |
| `internal/arch/m6502/jumpengine.go` | Hunks (shared with parts 14, 15, 16, 17) | 78ad449 |
| `internal/arch/m6502/split_table.go` | New file: followSplitJumpTable recognizes two indexed loads that write the pointer of an indirect jump | 78ad449 |
| `internal/arch/m6502/split_table_test.go`<br>`internal/disasm/split_table_test.go`<br>`internal/pipeline/split_table_test.go` | New test files | 78ad449 |

Follow an indirect `JMP` that reads its target from two arrays: one for low bytes and one for high bytes. Both indexed loads must use the same index register. The distance between the arrays limits the scan to 256 entries. The arrays stay byte data in the output.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestSplitTableSources|TestSplitTableSourcesRejectsOtherCode|TestSplitTableContains)$'
go test ./internal/disasm -run '^(TestSplitJumpTable|TestSplitJumpTableBounds)$'
go test ./internal/pipeline -run '^(TestSplitJumpTableOutput)$'
```

**Exit condition.** The module builds. The split-table tests pass. The output reassembles.

#### Part 14: Inline call operands

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 12, 13, 15, 16, 18) | bd0fbf4, e92923a |
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 8, 9, 10, 11, 12, 15) | e92923a |
| `internal/arch/m6502/banking_probe.go` | New file: allowedTransferTarget prevents a guessed transfer from establishing an unofficial instruction start | e92923a, 78a941e |
| `internal/arch/m6502/inline_call.go` | New file: inlineCallDataSize recognizes a dispatcher that replaces the return address with that address plus the size of its in... | bd0fbf4, 10ac520 |
| `internal/arch/m6502/jumpengine.go` | Hunks (shared with parts 13, 15, 16, 17) | bd0fbf4 |
| `internal/jumpengine/jumpengine.go` | Hunks | bd0fbf4 |
| `internal/arch/m6502/inline_call_test.go`<br>`internal/arch/m6502/plausible_inline_test.go`<br>`internal/disasm/jumpengine_test.go`<br>`internal/pipeline/inline_call_test.go` | New test files | bd0fbf4, 10ac520, c242145, e92923a, cc36663 |
| `internal/disasm/disasm_test.go` | Test hunks for this part | bd0fbf4 |

Tell inline call operands from jump tables. An indirect jump alone does not identify an inline table. A short dispatcher must remove the return address first. In `internal/jumpengine`, add the `inline` argument of `AddJumpEngine`, add `HandleInlineCallers`, and let `GetFunctionTableReference` report whether it found a table. Recognize helpers that pull the return address, add two or three bytes, and push it back. Code continues after the operands. Add the inline dispatcher check to the code probe of bank guesses.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestReturnAddressAdvance|TestExploreInlineReturnMapping|TestExploreInlineBankOperand|TestReturnAddressAdvanceRejectsOtherStackCode|TestExploreInlineOperandInCallerBank|TestPlausibleCodeStopsAtInlineDispatcher|TestInlineDispatcherRejectsTruncatedHelper|TestPlausibleDispatcherAfterCallUsesFixedBank)$'
go test ./internal/pipeline -run '^(TestInlineCallOutput|TestInlineBankOperandOutput)$'
# internal/disasm/jumpengine_test.go also has test functions for parts 16, 17: select the functions that match the hunks of this part
```

**Exit condition.** The module builds. The inline-call and plausible-inline tests pass.

#### Part 15: RTS dispatch tables

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 12, 13, 14, 16, 18) | a51843f, 2646647 |
| `internal/arch/m6502/banking.go` | Hunks (shared with parts 8, 9, 10, 11, 12, 14) | a51843f |
| `internal/arch/m6502/banking_stack.go` | Hunks (shared with parts 11, 12) | a51843f |
| `internal/arch/m6502/jumpengine.go` | Hunks (shared with parts 13, 14, 16, 17) | a51843f |
| `internal/arch/m6502/m6502.go` | Hunks (shared with parts 3, 8, 10, 16, 18) | a51843f |
| `internal/arch/m6502/rts_table.go` | New file: followRTSContinuation follows a return address pushed before the table target | a51843f, 2646647 |
| `internal/arch/m6502/rts_table_test.go`<br>`internal/disasm/rts_continuation_test.go`<br>`internal/pipeline/rts_table_test.go` | New test files | a51843f, 2646647 |
| `internal/arch/m6502/banking_stack_test.go` | Test hunks for this part | a51843f |

Follow an RTS dispatcher that pushes a high byte and a low byte and executes `RTS`. Support separate byte arrays and interleaved words, and add one to each stored address. Use known local stack values for RTS targets during mapping exploration. Follow stacked RTS table continuations.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestRTSTableSources|TestRTSTableSourcesRejectsOtherCode|TestRTSTableTargetLimit|TestRTSContinuationTarget)$'
go test ./internal/disasm -run '^(TestRTSTableKeepsStackedContinuation|TestRTSTableRejectsUnprovenContinuation)$'
go test ./internal/pipeline -run '^(TestRTSJumpTableOutput|TestRTSInterleavedTableEndsBeforeCode)$'
```

**Exit condition.** The module builds. The RTS table tests pass. The output reassembles.

#### Part 16: Indirect calls, split-table callers, and RAM callbacks

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 12, 13, 14, 15, 18) | c1f70de, dc052c5, ad379fa, 71bcc8d |
| `internal/arch/m6502/banking_cpu.go` | Hunks (shared with parts 8, 11, 12) | c1f70de |
| `internal/arch/m6502/banking_split_table.go` | New file: followSplitDispatch keeps local RAM and stack values through an indexed dispatch | 8ea317f |
| `internal/arch/m6502/callback.go` | New file: AllowInferredEntry requires code evidence for an unofficial opcode and excludes pointer bytes also used for indirect ... | ad379fa, 78a941e |
| `internal/arch/m6502/indirect_call.go` | New file: followStackedIndirectCall checks a software call that pushes the address after JMP minus one | dc052c5, ad379fa, 71bcc8d |
| `internal/arch/m6502/jumpengine.go` | Hunks (shared with parts 13, 14, 15, 17) | c1f70de, dc052c5, ad379fa, 71bcc8d, 51d59c4 |
| `internal/arch/m6502/m6502.go` | Hunks (shared with parts 3, 8, 10, 15, 18) | c1f70de, ad379fa |
| `internal/arch/m6502/prepared_table.go` | New file: followPreparedSplitTable permits preparation after the two pointer stores | 51d59c4 |
| `internal/arch/m6502/speculative_branch.go` | New file: AllowSpeculativeBranch permits a deferred NZ branch after a CPU RAM read | 78a941e |
| `internal/arch/m6502/split_caller.go` | New file: followCallerSplitTable follows a split table supplied to a linear helper | c1f70de |
| `internal/arch/m6502/split_caller_state.go` | New file: tableValue records an indexed ROM load and the version of its index | c1f70de |
| `internal/arch/m6502/split_table.go` | Hunks (shared with parts 13, 17) | c1f70de, ad379fa |
| `internal/disasm/disasm.go` | Hunks (shared with parts 8, 10, 12, 18) | ad379fa |
| `internal/disasm/parser.go` | Hunks (shared with parts 8, 10, 12, 18) | ad379fa |
| `internal/arch/m6502/banking_split_table_test.go`<br>`internal/arch/m6502/callback_test.go`<br>`internal/arch/m6502/speculative_branch_test.go`<br>`internal/arch/m6502/split_caller_test.go`<br>`internal/disasm/callback_test.go`<br>`internal/disasm/prepared_table_test.go`<br>`internal/disasm/split_caller_test.go` | New test files | 8ea317f, ad379fa, 71bcc8d, 78a941e, c1f70de, 51d59c4 |
| `internal/arch/m6502/branch_test.go`<br>`internal/disasm/banks_test.go`<br>`internal/disasm/jumpengine_test.go` | Test hunks for this part | ad379fa, dc052c5 |

Follow a software call that pushes a return address and executes an indirect `JMP`. Follow register and flag preparation before the pushes. Follow split tables that a caller prepares in RAM or CPU registers for a short helper. Follow callback pointers that main code stores in RAM for an interrupt. These entries are inferred, so the parser reads them after ordinary code and they cannot divide its instructions.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestExploreSplitDispatchKeepsRAMInputs|TestSplitDispatchRequiresExecutedPointerStores|TestSplitDispatchIndexBounds|TestLiteralStore|TestCallbackStateStaysInItsBankView|TestLiteralStoreRejectsOtherSources|TestStackedCallKeepsPointer|TestPreservesStackedCall|TestStackedCallAtStartOfContext|TestSpeculativeMaskedRAMBranchesRequireVariableFlags|TestCallTableHelperCacheTracksRAMState|TestDecodeTableInstruction)$'
go test ./internal/disasm -run '^(TestInterruptCallbackStoredByMain|TestStaticLiteralCallbackWithoutBanking|TestStackedSplitCallKeepsTargets|TestStackedCallWithRegisterPreparation|TestCallbackPointerBytes|TestCallbackRequiresAnIndirectUse|TestCallbackExcludesSharedDataPointers|TestCallbackDoesNotSplitKnownInstruction|TestPreparedSplitTable|TestCallerSplitJumpTable|TestCallerSplitJumpTableRejectsChangedSources)$'
```

**Exit condition.** The module builds. The indirect-call, split-caller, prepared-table, and callback tests pass.

#### Part 17: Find jump tables before function entries

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/jumpengine.go` | Hunks (shared with parts 13, 14, 15, 16) | 3d250fc |
| `internal/arch/m6502/jumpengine_context.go` | New file: jumpTableContext permits a dispatcher before its function entry | 3d250fc |
| `internal/arch/m6502/split_table.go` | Hunks (shared with parts 13, 16) | 3d250fc |
| `internal/arch/m6502/jumpengine_context_test.go` | New test files | 3d250fc |
| `internal/disasm/jumpengine_test.go` | Test hunks for this part | 3d250fc |

Look for jump tables before the analysis queues function entries. This stops a function entry from dividing a table that is known from its context.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestBackwardJumpTableRequiresRAMPointer|TestBackwardJumpContextStopsAtBoundaries)$'
```

**Exit condition.** The module builds. The context tests pass.

### Phase 6: Options and output integration

#### Part 18: Executed-code retention and operand labels

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 12, 13, 14, 15, 16) | 18cf538, 1f96b16, 0044aba |
| `internal/arch/m6502/m6502.go` | Hunks (shared with parts 3, 8, 10, 15, 16) | 0659a98, 1f96b16 |
| `internal/arch/m6502/parser.go` | Hunks (shared with parts 8, 10, 12) | 0659a98, 1f96b16 |
| `internal/disasm/banks.go` | Hunks (shared with parts 8, 9, 10, 12) | 0659a98, bf0a4f3, 0044aba |
| `internal/disasm/disasm.go` | Hunks (shared with parts 8, 10, 12, 16) | 0659a98 |
| `internal/disasm/executed.go` | New file: ExecutedCode returns copies of the executed opcode and operand ROM offsets | 0659a98, 2f32097, bf0a4f3 |
| `internal/disasm/merge.go` | Hunks (shared with parts 8, 9) | 18cf538 |
| `internal/disasm/parser.go` | Hunks (shared with parts 8, 10, 12, 16) | 0659a98, 7bdd04c, 2f32097, 1f96b16, 0044aba |
| `internal/disasm/executed_test.go`<br>`internal/pipeline/operand_labels_test.go` | New test files | 0659a98, 7bdd04c, 2f32097, 0bfc790, bf0a4f3, 0044aba, 18cf538 |
| `internal/disasm/banks_provenance_test.go`<br>`internal/disasm/banks_test.go`<br>`internal/disasm/merge_test.go`<br>`internal/disasm/speculative_flow_test.go` | Test hunks for this part | 1f96b16, 18cf538 |

Keep instructions that an emulator or a Code/Data Log executed. `Disasm.ExecutedCode`, `IsExecutedOpcode`, and `HasExecutionHints` expose the data. An explored instruction takes priority over inferred data. Executed overlaps need evidence for the target. Keep instructions whose operand labels come from other views, and turn names inside a decoded instruction into address constants. The data source for `executed` is the emulation stage of Part 19. The tests in this part set the data directly.

**Focused check.**

```sh
go build ./...
go test ./internal/disasm -run '^(TestExecutedCodeSample|TestExecutedContinuationAfterMappingStop|TestDisasmKeepsExecutedInstructions|TestExecutedBranchDoesNotProveTargetExecution|TestExecutedBranchToOperandUsesRelativeExpression|TestExecutedHintSplitsAnOwnedOperand|TestDisasmCutsInstructionOverExecutedOpcode|TestViewAnalysisSkipsCallToExecutedOperand)$'
go test ./internal/pipeline -run '^(TestImportedOperandLabelOutput)$'
```

**Exit condition.** The module builds. The executed, merge, and operand-label tests pass.

#### Part 19: The `-emulate` option

| File | Change | Source commits |
|------|--------|----------------|
| `docs/options.md` | Hunks (shared with parts 20) | 39c8daa |
| `internal/cli/cli.go` | Hunks | 39c8daa |
| `internal/options/options.go` | Hunks (shared with parts 20) | 39c8daa |

Add the option `-emulate <frames>`. The disassembler runs the emulator before the bank exploration. It passes the executed code starts as hints (`ExplorationHints.Emulated`) and prefers emulated bank origins. The option documentation in `docs/options.md` lists the supported mappers. Also take these hunks from `internal/disasm/banks.go` (`emulationHints`, `emulationTimeout`) and from `internal/mapper/trace.go` (the `Emulated` field of `ExplorationHints`) with their uses in `view.go` and `banking.go`. The source commits are 39c8daa, c225ff8, and 0659a98. The generated file list cannot separate these hunks from Part 8.

**Focused check.**

```sh
go build ./...
# the tests for this part are hunks of shared test files: run the tests of the touched packages
go test ./internal/arch/m6502 ./internal/disasm ./internal/mapper ./internal/pipeline
```

**Exit condition.** The module builds. A run with `-emulate` and without it both reassemble a banked test ROM. The CLI help shows the option.

#### Part 20: The `-quality` and `-quality-frames` options

| File | Change | Source commits |
|------|--------|----------------|
| `docs/options.md` | Hunks (shared with parts 19) | bf0a4f3, d81ad58, 664c2b3, 2f79ee2, 5a99529, 6c373a4 |
| `internal/options/options.go` | Hunks (shared with parts 19) | bf0a4f3 |
| `internal/pipeline/pipeline.go` | Hunks | 39c8daa, bf0a4f3 |
| `internal/pipeline/quality.go` | New file | bf0a4f3 |
| `internal/pipeline/quality_test.go` | New test files | bf0a4f3, 0044aba |

Add the options `-quality` and `-quality-frames <frames>`. The pipeline writes the quality report to stderr. With `-quality-frames`, the pipeline runs the emulator for the sample and does not add hints to the analysis. The option fails for a non-NES system and for `-binary`.

**Focused check.**

```sh
go build ./...
go test ./internal/pipeline -run '^(TestQualityExecutionSample|TestQualitySamplingRequiresNESCartridge|TestProtectedOperandBranchRoundTrip)$'
```

**Exit condition.** The module builds. The pipeline quality tests pass. `-quality-frames` with `-binary` returns an error.

### Phase 7: Documentation and audit

#### Part 21: Documentation and final audit

Make the user documentation match the code. See "Documentation faults to fix" below. Then compare the merged target with the source commit.

**Documentation faults to fix.**

| Fault | Evidence | Status |
|-------|----------|--------|
| `docs/mappers.md` said the pinned emulator has no mapper 34 hints. | Commit 92ac6f9 and the directory `mapperdb/bnrom` in the pinned module. | Fixed in the working tree after the review date. The new test `TestRunRecordsBNROMBankChange` passes. It covers BNROM only. NINA-001 emulation is not tested. |
| `docs/options.md` listed the emulator mappers without 34 and 66. | The pinned catalog has `gxrom` and `bnrom`. `TestRunRecordsGxROMBankChange` exists. | Fixed in the working tree after the review date. |

These three edits (`docs/mappers.md`, `docs/options.md`, `internal/emulation/emulation_test.go`) are uncommitted. They are not in source commit `7a69872`. Commit them on the branch before extraction, or add them to Parts 2, 19, and 21.

**Focused check.**

```sh
git diff --check
git diff 7a69872 <target-after-part-20> --stat   # expect only the documentation fixes
make build-all test lint
```

**Exit condition.** The final tree equals the source commit except for the listed documentation fixes.

## 7. Mixed-file ownership

A file in this table has hunks in more than one part. "Interleaved" means that the commit history alternates between parts. Interleaved files need the most care. Build the final text of such a file one part at a time, and use the commit order only as a guide.

| Path | Parts | Interleaved | Note |
|------|-------|-------------|------|
| `docs/mappers.md` | 5, 6, 11, 12, 13, 14, 15, 16, 18 | yes | Each part adds the paragraphs for its behavior. The paragraph order in the final file is the guide. |
| `docs/options.md` | 19, 20 | no | Part 19 takes the `-emulate` paragraph. Part 20 takes the quality paragraphs. |
| `internal/arch/m6502/banking.go` | 8, 9, 10, 11, 12, 14, 15 | yes | The core of the flow model. 29 commits change it. Part 8 takes the view result and stops. Parts 9 to 12, 14, and 15 add their own functions and call sites. |
| `internal/arch/m6502/banking_carry_test.go` | 11, 12 | no |  |
| `internal/arch/m6502/banking_cpu.go` | 8, 11, 12, 16 | yes | The abstract CPU state. Parts 8, 11, 12, and 16 add fields and operations. |
| `internal/arch/m6502/banking_cpu_test.go` | 8, 11, 12 | no |  |
| `internal/arch/m6502/banking_inherit_test.go` | 11, 12 | no |  |
| `internal/arch/m6502/banking_obsolete_test.go` | 10, 12 | no |  |
| `internal/arch/m6502/banking_ram.go` | 11, 12 | no |  |
| `internal/arch/m6502/banking_ram_test.go` | 11, 12 | no |  |
| `internal/arch/m6502/banking_stack.go` | 11, 12, 15 | yes | Part 11 adds local stack saves. Part 12 adds RAM interplay. Part 15 adds stack-built RTS targets. |
| `internal/arch/m6502/banking_stack_test.go` | 11, 15 | yes |  |
| `internal/arch/m6502/banking_test.go` | 8, 9, 10 | no |  |
| `internal/arch/m6502/jumpengine.go` | 13, 14, 15, 16, 17 | yes | Parts 13 to 17 each add one detection path. |
| `internal/arch/m6502/m6502.go` | 3, 8, 10, 15, 16, 18 | yes | Part 3 takes the KIL condition. Part 8 takes the view analysis. Parts 10, 15, 16, and 18 take their fields and interface methods. |
| `internal/arch/m6502/parser.go` | 8, 10, 12, 18 | yes | Part 8 takes the view analysis start. Parts 10, 12, and 18 take the code evidence checks. |
| `internal/arch/m6502/plausible_test.go` | 10, 11 | no |  |
| `internal/arch/m6502/returns_test.go` | 10, 11 | no |  |
| `internal/arch/m6502/split_table.go` | 13, 16, 17 | no | Part 13 adds the file. Parts 16 and 17 extend it. |
| `internal/disasm/banks.go` | 8, 9, 10, 12, 18 | yes | Part 8 takes the per-view analysis. Part 9 takes the origin choice. Part 19 takes the emulation hints (not listed in the Parts column). |
| `internal/disasm/banks_provenance_test.go` | 12, 18 | yes |  |
| `internal/disasm/banks_test.go` | 8, 10, 16, 18 | yes |  |
| `internal/disasm/disasm.go` | 8, 10, 12, 16, 18 | yes | Part 8 takes the fields. Later parts add small hooks. |
| `internal/disasm/disasm_test.go` | 8, 14 | no |  |
| `internal/disasm/entries_test.go` | 9, 12 | no |  |
| `internal/disasm/jumpengine_test.go` | 14, 16, 17 | no |  |
| `internal/disasm/merge.go` | 8, 9, 18 | no | Part 8 takes the merge. Part 9 takes the origin merge. Part 18 takes the operand-label hunk. |
| `internal/disasm/merge_test.go` | 8, 9, 18 | no |  |
| `internal/disasm/parser.go` | 8, 10, 12, 16, 18 | yes | Part 8 takes the view-aware parser. Parts 10, 12, 16, and 18 take their checks. |
| `internal/disasm/speculative_flow_test.go` | 10, 12, 18 | no |  |
| `internal/mapper/layout.go` | 4, 5, 7, 8, 10, 11 | yes | Part 4 takes the state model. Part 8 takes `selectMapping`. Part 10 takes the guess helpers. Part 11 takes carry-related reads. |
| `internal/mapper/mapper.go` | 4, 7 | no |  |
| `internal/mapper/mmc1.go` | 4, 5, 7 | yes |  |
| `internal/mapper/mmc3.go` | 4, 5, 7 | yes |  |
| `internal/mapper/mmc_test.go` | 4, 8, 9 | no |  |
| `internal/mapper/model.go` | 4, 5, 6, 7 | yes | Part 4 takes the interface. Part 5 takes the board layouts. Part 6 takes the MMC2 layout. Part 7 takes the RAM size. |
| `internal/mapper/simple.go` | 4, 5 | yes |  |
| `internal/mapper/trace.go` | 8, 10, 12 | no | Part 8 takes the view result types. Part 19 also takes the `Emulated` hint field. |
| `internal/mapper/view.go` | 8, 9, 10, 12 | no | Part 8 adds the file. Parts 9, 10, and 12 add view fields and entry rules. |
| `internal/options/options.go` | 19, 20 | no |  |
| `internal/vars/vars.go` | 8, 10 | no |  |
| `internal/vars/vars_test.go` | 8, 10 | no |  |

Files that have no owner: none. The generator checked that each of the 176 changed files has an owner part.

## 8. Deferred proposals

### 8.1 Split Part 12 by behavior

**Scope.** Part 12 has 42 owned files and the largest hunks in `banking.go`. If review shows that it is too big, split it into four parts:

1. Zero-page and pointer RAM: a455ea7, cc36663, fa79960, b073b1b, 8afd2be.
2. Caller RAM through helpers, polling, and cartridge RAM: 3e8383e, 0bfc790, 8cbae76, 3566dcf, 26ce8ba.
3. Loops and pointer selection: e70aa75, fcb557f, 2ecfc6b.
4. Retirement and modification of RAM values: a99f7b5, bfff5ec, the RAM part of 8ea317f, and 78a941e.

**Required shared contracts.** The `registers` struct in `banking_cpu.go` and the `ramInputs` type in `banking_ram_set.go`. These files reference each other (the file graph shows a cycle between `banking_cpu.go` and the `banking_ram*.go` files), so sub-part 1 must add the type definitions that the other sub-parts use.

**Exit conditions.** Each sub-part builds and passes its focused tests. No sub-part leaves unused code. `golangci-lint run` passes for each.

### 8.2 Emulator hints for mappers 9, 10, and 11

**Scope.** The pinned `nesgoemu` catalog (`pkg/mapper/mapperdb`) has directories for `axrom`, `bnrom`, `cnrom`, `gtrom`, `gxrom`, `mmc1`, `mmc3`, `mxm`, `nrom`, `rainbow`, `unrom512`, and `uxrom`. It has none for MMC2, MMC4, or Color Dreams.

**Required shared contracts.** New mappers in `nesgoemu`, a new pinned version, and a recorder test for each mapper in `internal/emulation`.

**Exit conditions.** The pinned catalog lists the mappers. `emulation_test.go` covers each one. `docs/options.md` and `docs/mappers.md` name them.

## 9. Progress record

No part has merged. The checks in the right column are the checks that Part 21 and the extractions must run. Fill in each subsection when the part merges.

### Part 1: Quality measurement library

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 2: Emulation recorder and nesgoemu dependency

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 3: Stop tracing at KIL opcodes

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 4: Mapper register-state model

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 5: Boards with a PRG latch: mappers 11, 30, 34, and 66

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 6: MMC2 and MMC4: mappers 9 and 10

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 7: Cartridge RAM model

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 8: Bank-view exploration contract

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 9: Bank origin selection

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 10: Speculative bank exploration

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 11: Bank register state in the 6502 flow model

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 12: RAM and pointer tracking in bank exploration

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 13: Split indirect jump tables

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 14: Inline call operands

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 15: RTS dispatch tables

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 16: Indirect calls, split-table callers, and RAM callbacks

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 17: Find jump tables before function entries

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 18: Executed-code retention and operand labels

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 19: The `-emulate` option

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 20: The `-quality` and `-quality-frames` options

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 21: Documentation and final audit

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

## Appendix: commit index

| Commit | Title | Parts with hunks |
|--------|-------|------------------|
| 39c8daa | disasm: analyze bank views with emulation hints and quality report | 1, 2, 4, 8, 19, 20 |
| 0543852 | disasm: choose bank origins by known code and power-on vectors | 9 |
| c225ff8 | disasm: prefer emulated bank origins and keep guessed swap modes out of mmc3 exploration | 9 |
| 0659a98 | emulation: run several input scripts and keep executed instructions intact | 2, 18 |
| 659682a | mapper: add mmc2 and mmc4 prg banking | 6, 8 |
| 4db5d9f | disasm: preserve bank guesses and validate branch paths | 8, 10 |
| f8a1235 | disasm: constrain speculative bank exploration | 8, 10 |
| 10f1670 | disasm: keep calls and branches in their selected banks | 10 |
| 3c9f396 | mapper: add gxrom prg banking | 5, 11 |
| bfbe048 | disasm: follow bank switches through zero-page constants | 11 |
| 8d82c00 | disasm: stop code tracing at cpu halt opcodes | 3 |
| 12de540 | disasm: preserve caller banks through state joins | 8, 11 |
| bd0fbf4 | disasm: distinguish inline call operands from jump tables | 14 |
| 78ad449 | disasm: follow split indirect jump tables | 13 |
| a455ea7 | disasm: resolve bank accesses through known ram pointers | 12 |
| 7bdd04c | disasm: retain executed code after possible bank changes | 18 |
| 733a1df | disasm: preserve stack-saved bank registers across calls | 11 |
| 10ac520 | disasm: refine carry flow and skip inline call operands | 11, 14 |
| 2f32097 | disasm: require target evidence for executed overlaps | 18 |
| 18cf538 | disasm: preserve instructions with imported operand labels | 18 |
| a51843f | disasm: follow rts jump tables and stack-built targets | 15 |
| c242145 | disasm: track return addresses for inline call operands | 11, 14 |
| cc36663 | disasm: preserve unchanged zero-page values across calls | 12, 14 |
| ab7beef | disasm: validate new return banks after guessed calls | 10 |
| d68644e | disasm: prioritize known code over speculative bank entries | 8, 10 |
| fa79960 | disasm: retain caller register references in zero-page values | 12 |
| e70aa75 | disasm: preserve zero-page pointers through bounded copy loops | 12 |
| 3e8383e | disasm: carry caller ram through bank helpers | 10, 12 |
| 4f8b9a5 | disasm: preserve fallback instruction paths | 10, 11 |
| 0bfc790 | m6502: preserve bank helper inputs and polling paths | 12, 18 |
| e17fe95 | mapper: avoid allocations when reading bank windows | 4, 6 |
| 7e63dce | mapper: exclude RAM and I/O from PRG bank resolution | 4 |
| ace467a | mapper: compute read dependencies without enumerating banks | 4, 6 |
| 3566dcf | disasm: decode vector handlers before additional entries | 8, 12 |
| b073b1b | m6502: preserve zero page across unrelated indirect stores | 12 |
| 8afd2be | m6502: track full zero page and preserve guessed paths | 12 |
| e92923a | m6502: recognize inline dispatchers in code probes | 14 |
| 8cbae76 | m6502: track cpu and cartridge ram across banked calls | 7, 12 |
| 26ce8ba | disasm: clear unrelated caller banks from static entries | 12 |
| fcb557f | m6502: preserve pointer selection across loop exits | 12 |
| 2ecfc6b | m6502: retain pointer selection origins and indices | 12 |
| c1f70de | m6502: follow split tables supplied through call helpers | 2, 16 |
| 30b09ed | mapper: add color dreams banking and bus conflict rules | 5, 6, 8 |
| 2dcfde3 | mapper: add unrom512 banking and board register ranges | 2, 5, 8 |
| 2646647 | m6502: follow stacked rts table continuations | 15 |
| bf0a4f3 | quality: measure sampled coverage and detect regressions | 1, 18, 20 |
| 1f96b16 | m6502: preserve explored code at inferred data references | 18 |
| bfff5ec | disasm: track ram modifications and retain earlier bank guesses | 12 |
| d81ad58 | quality: check effective addresses and cross-bank operands | 1, 2, 20 |
| a99f7b5 | m6502: release obsolete caller snapshots | 12 |
| 0044aba | disasm: add mapper 34 and retain executed overlaps | 5, 7, 12, 18, 20 |
| 664c2b3 | quality: validate candidate flow and identify raw overlaps | 1, 20 |
| dc052c5 | m6502: follow stacked indirect-call continuations | 16 |
| ad379fa | m6502: follow ram callbacks and stacked split-table calls | 16 |
| 71bcc8d | m6502: follow software calls through register preparation | 16 |
| 2f79ee2 | quality: compare warnings and code outside execution samples | 1, 20 |
| 51d59c4 | m6502: follow split tables through pointer-preserving preparation | 16 |
| 5a99529 | quality: separate execution evidence and track unobserved code changes | 1, 20 |
| 6c373a4 | quality: track cpu output views and indirect pointer reads | 1, 20 |
| 92ac6f9 | deps: update nesgoemu with mapper 34 support | 2 |
| 8ea317f | m6502: preserve stack and ram across banked dispatch | 7, 8, 10, 11, 12, 16 |
| 3d250fc | m6502: find jump tables before function entries | 17 |
| 78a941e | update | 10, 12, 14, 16 |
| 7a69872 | fixes | formatting of all parts |

