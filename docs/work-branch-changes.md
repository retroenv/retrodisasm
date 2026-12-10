# Work branch changes: `bank-views-emulation`

This file is a plan to move the branch `bank-views-emulation` to `main` in small parts. It does not authorize staging, commits, pushes, rebases, or merges. Run those operations only when the user requests them.

For the quality work checkpoint at `59827e1` and instructions to resume on another PC, see [Banked NES disassembly: resume plan](bank-quality-resume.md).

**Update 2026-10-27.** The fixed source moved from `7a69872` to `b9f18ac`. The branch has 57 new commits. Section 1 lists the new counts and the probes of this update. The plan now merges in **stages**. Each stage is a working improvement for users: better output, a new supported mapper, or a new option. A stage is not a library without a caller. Section 4 gives the stage order. Parts 1-21 keep their numbers and file lists. Parts 22-42 cover the new commits. Some parts are split between two stages (14, 15, 26, 28, 38, 39). The part sections say which hunks go to which stage.

**Update 2026-10-27 (refactor commit).** The fixed source moved from `b9f18ac` to `099b6a9`. Commit `099b6a9` contains only the review refactor (section 1, "Review refactor commit"). It removes duplicated code and groups struct fields. It does not change analysis results. The part file lists did not change, except for two rows: `internal/emulation/operand_views.go` is deleted, and `internal/mapper/mapper_test.go` is a new mixed file. Section 5 tells how to extract the shared helpers of the refactor.

**Update 2026-12-10 (audit).** Stage S2 is on `main` as `d090c37`. `main` is at `255d6c2`. The source branch is at `82f23d8` and does not have these two commits of `main`. The fixed source of this plan is still `099b6a9`. The 21 code commits that the branch has after `099b6a9` are not in a part. Section 10 lists the open items of the audit. [Audit findings](audit-findings.md) lists the defects that the audit found in the code.

## 1. Scope and verified base

| Item | Value |
|------|-------|
| Review date | 2026-10-27 (previous review: 2026-10-24 at `7a69872`) |
| Source branch | `bank-views-emulation` at `099b6a9863de1726116f5b87bbdcbc312dfe8fdd` |
| Previous sources | `b9f18acfd14092f81eed10e84d9883757db23702` (start of this review), `7a6987204282261a3ceef4a82b82649ea1390488` (review of 2026-10-24) |
| Target | local `main` at `7551dcd03e75915a293197029cfe862076f4fa27` |
| Merge base | `7551dcd03e75915a293197029cfe862076f4fa27` (the target) |
| Working tree | Clean at the start of the review (`git status --short` printed nothing). After commit `099b6a9`, only this plan is changed. |
| Remote refs | Local refs. No `git fetch` ran. |
| Commits | 125 commits in `main..099b6a9`: 122 normal commits and 3 merges of `main` |
| Two-dot diff `main 099b6a9` | 368 files changed, 42523 insertions, 854 deletions |
| Three-dot diff `main...099b6a9` | 368 files changed, 42523 insertions, 854 deletions |
| New since `7a69872` | 58 commits, 332 files changed, 22396 insertions, 2892 deletions |
| Refactor commit `b9f18ac..099b6a9` | 1 commit, 225 files changed, 4606 insertions, 4120 deletions |

The two counts are equal because the target is an ancestor of the source. The source has 329 new files and 39 changed files. No file was renamed or deleted after `7a69872`. Commit c3035b9 added `internal/emulation/operand_views.go`, and the refactor commit deleted it again. The refactor commit changed `internal/mapper/mapper_test.go`, a file of `main` that the branch did not change before.

Commit titles do not match merge parts. Two new commits need the patch to classify:

- `6e7f614` ("fixes") adds this plan and the three documentation and test edits that the previous review left uncommitted (Part 21).
- `1aa203f` ("update") adds inline-reader helpers, counter loops, and RAM word helpers (Part 32).

Commit `59827e1` is a checkpoint of unfinished work with known ROM quality regressions. Commit `b9f18ac` adds only `docs/bank-quality-resume.md` and changes two lines of this plan. Commit `099b6a9` is the review refactor.

### Review refactor commit

The review of 2026-10-27 also changed code on the branch. It removed duplicated code and grouped struct fields by responsibility (see `.claude/go-standards.md`, "Struct fields"). It made no change to analysis results. Commit `099b6a9` ("all: remove duplicated code and group struct fields") contains these changes and nothing else. It is the fixed source of this plan. The refactor renamed and merged some tests. The focused checks in this plan use the test names of `099b6a9`. A script checked that each test name in a `-run` pattern of this plan exists in `099b6a9`.

### Gates on the source branch

On 2026-10-27, `docs/bank-quality-resume.md` records that `GOWORK=off make lint test` passed on `59827e1`, including race tests. Commit `b9f18ac` changes only documentation. The gates of the refactor commit `099b6a9` are in the progress record (section 9).

### Probes that ran

Each probe used a detached worktree of `main` in the scratchpad directory. The source branch and its working files did not change. `GOPROXY=off` was set. The probes of 2026-10-24 are in the first table. The probes of 2026-10-27 are in the second table. They answer the question: can the stage merge alone on `main` as a working improvement?

| Probe (2026-10-24) | Setup | Command | Result |
|-------|-------|---------|--------|
| Quality library | `main` plus `internal/quality` from the source | `go vet ./internal/quality`, `go test ./internal/quality` | Passed |
| Emulation package | `main` plus `internal/emulation`, `go.mod`, `go.sum` from the source | `go test ./internal/emulation` | Passed |
| Mapper package | `main` plus `internal/mapper` and `internal/offset/offset.go` from the source | `go test ./internal/mapper` | Passed |
| Mapper package, full build | Same setup | `go build ./...` | Failed in `internal/arch/m6502/banking.go`: `undefined: mapper.Trace` and `unknown field Traces` |
| Mapper without the view contract | Same setup, with `main` versions of `trace.go` and `cdl.go`, and without `view.go` and `view_test.go` | `go build ./...` | Passed |
| Mapper without the view contract, tests | Same setup | `go test ./internal/mapper` | Test build failed in `entry_test.go`, `mmc_test.go` (lines 269-341), and `ram_modes_test.go:31`, which use view types |
| KIL fix | `main` plus `halt_test.go` from the source | `go test ./internal/disasm -run TestDisasmStopsAtKIL` | Failed without the fix and passed with the one-line fix |

| Probe (2026-10-27) | Setup | Result |
|-------|-------|--------|
| S1: KIL fix | `main` plus the `m6502.go` hunk of 8d82c00 and `halt_test.go` | The test fails without the fix and passes with it. `./internal/disasm`, `./internal/arch/m6502`, and `./internal/pipeline` pass. |
| S2: quality report (first form, see section 9) | `main` plus `internal/quality`, `internal/emulation`, `go.mod`, `go.sum`, `internal/pipeline/pipeline.go`, `internal/pipeline/quality.go`, `internal/options/options.go` without the `Emulate` lines, `internal/mapper/instruction_location.go`, `internal/mapper/expansion.go` with the GTROM register constants, and a 25-line `internal/disasm/executed.go` shim | Build passed. Tests of mapper, m6502, disasm, pipeline, quality, emulation, and jumpengine passed. `golangci-lint run ./...` reported 0 issues. `-quality -quality-frames 10` printed the report for NROM, MMC1, UNROM, MMC3, and AxROM ROMs. The `hinted` subtest and `TestProtectedOperandBranchRoundTrip` need `-emulate` and move to S12. |
| S3: dispatch discovery | `main` plus the non-banking hunks of Parts 13, 14, and 15, with tests changed from mapper 9 and 30 to mappers 0, 2, and 7, and two new NROM pipeline tests | Build passed. Tests of mapper, m6502, disasm, pipeline, and jumpengine passed. `golangci-lint run ./...` reported 0 issues. Without the hooks, the split-table and RTS tests fail, also for NROM. |
| S4 option A: boards on the `main` model | `main` plus nine latch boards (11, 30, 34, 66, 71, 79, 111, 180, 232) adapted to the `main` mapper model, with the three-state bus conflict | Build passed. Tests of mapper, m6502, disasm, pipeline, and jumpengine passed. Lint reported one `perfsprint` finding in the new test file. 17 real ROMs of these mappers reassembled ("Verification successful"). `main` rejects them. |
| S4 option B: branch mapper model without views | Branch `internal/mapper` without `view.go` and `view_write.go`, with `main` versions of `trace.go` and `cdl.go`, and with the RAM state of Part 7 disabled | Output was byte-identical to `main` on 36 random ROMs and 6 real MMC1 and MMC3 ROMs. All board pipeline tests passed, including MMC2 and MMC4. |
| Part 7 on `main` | Option B with the RAM state enabled | MMC3 output changed on 6 of 12 random ROMs and 3 of 3 real ROMs. The MMC1 output of "720 Degrees" became worse (67 more mapping-dependent records). All output reassembled. |
| S5: Parts 4 and 8 | 39c8daa without documentation, `go.mod`, emulation, quality, CLI, and options, merged onto `main`, with a stub for `emulationEntries` | Build passed. Tests of mapper, m6502, pipeline, and vars passed. In disasm, only `TestEmulationHintsWithoutBanking` (Part 19) failed. |

Quality measurement of the S5 probe with `-quality-frames 300`. All outputs reassembled.

| ROM | Mapper | `main` coverage | S5 probe coverage |
|-----|--------|------|-----------|
| 720 Degrees | MMC1 | 85.7% | 95.9% |
| Abadox | MMC1 | 37.8% | 37.8% |
| Addams Family (Pugsley's) | MMC1 | 74.2% | 94.9% |
| 1943 | UNROM | 98.0% | 68.3% (regression) |
| 3-D WorldRunner | UNROM | 45.9% | 46.1% |
| L'Abbaye des Morts | UNROM | 93.3% | 100% |
| 8 Eyes | MMC3 | 67.4% | 99.3% |
| Adventure Island 3 | MMC3 | 42.1% | 88.8% |
| Adventure Island II | MMC3 | 38.9% | 84.3% |
| Aladdin | AxROM | 87.6% | 94.1% |
| Arch Rivals | AxROM | 58.3% | 73.8% |
| Battletoads-Double Dragon | AxROM | 31.9% | 59.9% |

The probe patches are not in the repository. Each extraction must build its candidate again from the source commit.

A small Go program (`go/types`) listed the references between files of one package for the 2026-10-24 review. The dependency notes of Parts 1-21 come from it. The dependency notes of Parts 22-42 come from the patches. These notes do not prove that a part builds alone. Each stage must pass its own checks on the target.

## 2. Excluded work

| Item | Reason |
|------|--------|
| The three merge commits of `main` (83dd0a8, b2599ba, d5a84a7) | They bring no change that the target lacks. Do not replay them. |
| The `replace` line for `nesgoemu` in the `go.mod` hunk of 39c8daa | It points to a local path. Commit 0659a98 removed it. The final `go.mod` has none. |
| Commit 7a69872 as a separate change | It reformats code. Fold its formatting into each part. |
| `docs/work-branch-changes.md` and `docs/bank-quality-resume.md` | Planning documents. Remove them from `main` after the last stage (see `.claude/development-standards.md`). |
| Commit 59827e1 as one part | A checkpoint with known regressions. See deferred proposal 8.3. |
| Emulator hints for mappers 9, 10, 11, and 232 | The pinned `nesgoemu` has no catalog entry for them. See deferred proposal 8.2. |

## 3. Merge method and common checks

Use these rules for every stage:

1. At the start of the stage, recompute the difference from the fixed source commit `099b6a9863de1726116f5b87bbdcbc312dfe8fdd`.
2. Build the candidate from the current target in an isolated checkout. Keep the source branch and its working files unchanged.
3. Extract by hunk. Adapt the code to the target interfaces. Do not copy a mixed file in full.
4. A stage must be a working improvement. It must have a caller and a visible effect: a new or better output, a new supported mapper, a new option, or less time or memory. Do not merge a library or a field that only a later stage uses. Move such hunks to the stage that uses them.
5. Run the focused checks of each part in the stage. Then run the full project gates once on the complete candidate.
6. From stage S3 on, measure the candidate with the measurement branch against the previous target (see "Stage measurement" below). Record the result. A coverage loss on a ROM blocks the stage until it is fixed or until the user accepts it.
7. Record the tested commit, the dependency versions, the commands, and the results. A passing test on the source branch does not prove that an extracted candidate passes.
8. Merge one approved stage at a time. Use the new target as the base of the next stage. A stage can merge as one commit for each part.
9. If a check fails, stop. Repair the candidate before any dependent stage.
10. For a documentation-only part, check the text, the references, and `git diff --check`. Do not run Go checks.

Project gates (from the `Makefile`):

| Gate | Command |
|------|---------|
| Build | `make build` (`CGO_ENABLED=0 go build ./...`) |
| Tests | `make test` (`go install -buildvcs=false .`, then `go test -timeout 180s -race ./...`) |
| Lint | `make lint` (`CGO_ENABLED=0 golangci-lint run`, then `retrogolint`) |

Cap the memory of test runs and ROM runs. Example: `systemd-run --user --scope -p MemoryMax=4G -p MemorySwapMax=0 env GOMAXPROCS=4 GOMEMLIMIT=3GiB make test`.

**Measurement branch.** `main` has no emulator before stage S12, so `-quality-frames` is not available on `main` until then. The local branch `measure-coverage` holds the emulator and the coverage code for the measurements. It is `main` plus one commit that adds Parts 2 and 20 and the coverage files of Parts 1, 26, and 41.

- Do not merge `measure-coverage` to `main` before stage S12. Do not use it as a source of output changes.
- After each stage merges, merge the new `main` into `measure-coverage`.
- To measure a candidate, merge it into `measure-coverage` in an isolated checkout, and build the binary there. Do not record that merge on the branch.
- The measurement code does not change the analysis. Check this for each stage: without `-quality-frames`, the assembly of the measurement build must be byte-identical to the assembly of the candidate.
- Stage S12 takes the difference between `measure-coverage` and `main`. It does not extract these files again from the source, because the branch has fixes that the source does not have (see Part 20 in section 9).

**Stage measurement.** Use a fixed list of ROMs for each mapper that the stage changes, and the same frame count for each run (the probes used `-quality-frames 300`). Run the target and the candidate one ROM at a time with a memory cap. Record for each ROM: reassembly result, sampled coverage, time, and maximum RSS. The local ROM corpus (`internal/testroms`) is not in Git. Record the PRG checksums of the ROMs with the result.

Dependency control:

- At `099b6a9`, `go.mod` adds one requirement: `github.com/retroenv/nesgoemu v0.0.0-20261027004052-fd5bc4174b48`. The `retrogolib` pin does not change.
- The source has no `replace` line and no `go.work` file. Keep it so. Run Go commands with `GOWORK=off` when a parent directory has a workspace file.
- A separate commit before stage S2 moves the `retrogolib` pin to `v0.0.0-20261103145819-955419e56508` (`955419e`). That commit corrects the memory categories of `adc`, `eor`, `ora`, and `sbc` and adds `Opcode.Size`. It changes the output. The plan was to keep `go.mod` and `go.sum` out of stage S2. The merged stage did not do this: the S2 commit `d090c37` on `main` contains the pin change.
- The measurement branch and stage S12 add the `nesgoemu` requirement. The pin on the measurement branch is `v0.0.0-20261103051526-30a961334786`, and it uses the same `retrogolib` pin as `main`. Run `go mod tidy` in the candidate and check that it makes no change.

## 4. Stages and dependencies

Each stage depends only on stages with a lower number. The stage table has no cycle. The "Evidence" column names the probe that showed a working stage on `main`. "Not probed" means that the stage order comes only from the dependency notes.

| Stage | User-visible improvement | Parts | Requires | Review risk | Evidence |
|-------|--------------------------|-------|----------|-------------|----------|
| S1 | Code tracing stops at KIL (jam) opcodes | 3 | - | Low | Probe S1 |
| S2 | New option `-quality`: a report of heuristic quality signals for every NES ROM | 1 (signal files), 20 (`-quality` only) | - | Low | Probe S2, then remove the emulator (2026-11-03) |
| S3 | Split jump tables, RTS tables, and inline call operands are decoded, also in unbanked ROMs | 13, 14a, 15a | - | Medium | Probe S3 |
| S4 | New mappers 9, 10, 11, 30, 34, 66, 71, 79, 111, 180, and 232; single-bank boards map at power-on | 4, 5, 6, 22, 23, 24, 25, 38a, 39a | - | Medium | Probe S4 option B (A as fallback) |
| S5 | Bank views: each bank is traced at the CPU origin where it runs; large coverage gains on MMC1, MMC3, and AxROM | 8, 28b | S4 | High | Probe S5; fix or accept the 1943 regression |
| S6 | Bank origins from known code and power-on vectors; cleaner output origin by quality score | 9, 41 (without its coverage files) | S2, S5 | Medium | Not probed |
| S7 | Speculative bank exploration; fewer split instructions at guessed targets | 10, 28a | S5 | High | Not probed |
| S8 | Bank switches through zero-page constants, carry flow, and stack saves | 11 | S4, S7 | High | Not probed |
| S9 | RAM and pointer tracking across banked calls; parse order; faster joins | 7, 12, 30, 31 | S7, S8 | High | Not probed; Part 7 alone makes output worse |
| S10 | Banked dispatch: indirect calls, split-table callers, RAM callbacks, inline and RTS tables in banked code, inferred-entry evidence | 14b, 15b, 16, 17, 29 | S3, S9 | High | Not probed |
| S11 | Interleaved, stepped, and high-byte-first tables; ROM-table callbacks; ROM data pointers | 33 | S10 | Medium | Not probed |
| S12 | New options `-emulate` and `-quality-frames`; sampled coverage in the quality report; executed code stays code; execution evidence at CPU addresses; hints for mappers 71 and 79 | 1 (coverage files), 2, 18, 19, 20 (`-quality-frames`), 26, 27, coverage files of 41 | S2, S6, S9 | High | Not probed |
| S13 | Inline readers, complementary branch conditions, computed RTS targets | 32 | S10 | Medium | Not probed |
| S14 | Caller RAM sources and value precision | 34 | S11, S13 | High | Not probed |
| S15 | RAM interrupt handlers | 35 | S10, S14 | High | Not probed |
| S16 | Module vectors and copied return code; GTROM control reads and Quattro roots in exploration | 36, 38b, 39b | S12, S14 | Medium | Not probed |
| S17 | Inline-call continuation | 37 | S9, S13, S14 | Medium | Not probed |
| S18 | Code copied to RAM: trampolines, RAM branches, ROM calls | 40 | S15 | Medium | Not probed |
| S19 | Checkpoint work of 59827e1, after its regressions are fixed | 42 | S14-S18 | High | Hold |
| S20 | Documentation and final audit | 21 | all | Low | - |

Stages S1, S2, S3, and S4 have no dependency. They can merge in any order. S2 does not give the coverage measurement. The measurement branch gives it (see section 3). S4 option B adds the branch mapper model (Part 4) with no output change for the old mappers. Option A adapts the boards to the `main` model. Use option A only if Part 4 review blocks the stage, because S5 replaces the adapted code.

Part to stage map. "a" is the part of a split part that the earlier stage takes. "b" is the rest.

| Part | Stage | Part | Stage | Part | Stage |
|------|-------|------|-------|------|-------|
| 1 | S2, S12 | 15a, 15b | S3, S10 | 29 | S10 |
| 2 | S12 | 16 | S10 | 30 | S9 |
| 3 | S1 | 17 | S10 | 31 | S9 |
| 4 | S4 | 18 | S12 | 32 | S13 |
| 5 | S4 | 19 | S12 | 33 | S11 |
| 6 | S4 | 20 | S2, S12 | 34 | S14 |
| 7 | S9 | 21 | S20 | 35 | S15 |
| 8 | S5 | 22 | S4 | 36 | S16 |
| 9 | S6 | 23 | S4 | 37 | S17 |
| 10 | S7 | 24 | S4 | 38a, 38b | S4, S16 |
| 11 | S8 | 25 | S4 | 39a, 39b | S4, S16 |
| 12 | S9 | 26 | S12 | 40 | S18 |
| 13 | S3 | 27 | S12 | 41 | S6 |
| 14a, 14b | S3, S10 | 28a, 28b | S7, S5 | 42 | S19 |

Part dependencies (each part depends only on parts in its own stage or in an earlier stage):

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
| 13 | Split indirect jump tables | - | Medium |
| 14a | Inline call operands, static | - | Medium |
| 14b | Inline call operands in bank exploration and code probes | 14a, 10, 11 | Medium |
| 15a | RTS dispatch tables, static | - | Medium |
| 15b | RTS targets from stack values in bank exploration | 15a, 11 | Medium |
| 16 | Indirect calls, split-table callers, and RAM callbacks | 12, 13, 14b, 15b | High |
| 17 | Find jump tables before function entries | 16 | Low |
| 18 | Executed-code retention and operand labels | 10, 12 | High |
| 19 | The `-emulate` option | 2, 9, 18 | Medium |
| 20 | The `-quality` and `-quality-frames` options | 1, 2 | Medium |
| 21 | Documentation and final audit | all | Low |
| 22 | Mapper 180: inverted UNROM | 4, 5 | Low |
| 23 | Mapper 71: Camerica and Fire Hawk | 4, 5 | Low |
| 24 | Mapper 79: NINA-003 and NINA-006 | 4, 5 | Low |
| 25 | Single PRG bank boards map at power-on | 4, 5, 24 | Low |
| 26 | Execution evidence at CPU addresses and quality report extensions | 1, 2, 18, 19, 20 | Medium |
| 27 | Emulator hints for mappers 71 and 79 | 2, 19, 23, 24, 26 | Low |
| 28a | No instructions from stale branch references | 10 | Low |
| 28b | Merged label split keeps overlapping records | 8 | Low |
| 29 | Evidence for inferred entries | 10, 16 | Medium |
| 30 | Bank-view parse order and speculative return checks | 10, 12 | Medium |
| 31 | RAM join performance | 12 | Low |
| 32 | Inline readers, branch conditions, and computed RTS targets | 11, 12, 14b, 15b, 23 | Medium |
| 33 | Table dispatch extensions and ROM-table callbacks | 12, 13, 16, 24, 30 | Medium |
| 34 | Caller RAM sources and value precision | 32, 33 | High |
| 35 | RAM interrupt handlers | 12, 16, 32, 33, 34 | High |
| 36 | Module vectors and copied return code | 16, 34 | Medium |
| 37 | Inline-call continuation | 14b, 30, 32, 34 | Medium |
| 38a | Mapper 111: GTROM model | 4, 5, 24 | Low |
| 38b | GTROM control reads in bank exploration | 38a, 14b, 19, 36 | Medium |
| 39a | Mapper 232: Quattro model | 4, 5 | Low |
| 39b | Quattro root keys in bank exploration | 39a, 8, 36, 38b | Low |
| 40 | Code copied to RAM | 35 | Medium |
| 41 | Bank output origin by instruction quality | 1, 9 (and 26 if `merge_quality.go` needs it) | Medium |
| 42 | Checkpoint 59827e1 | 34, 35, 36, 37 | High |

The previous plan had Part 20 require Part 18 and Parts 13, 14, and 15 require Parts 8 and 11. The S2 and S3 probes show that these requirements apply only to the hunks that use execution hints or bank exploration. Those hunks now belong to Parts 19, 14b, and 15b. Part 13 has no bank-exploration hunk.

## 5. How to use the file lists

Each part has a table with three columns:

- **File**: the path in the source commit. Every path exists in `099b6a9`.
- **Change**: "New file" means that the part adds the whole file. "Hunks" means that the part takes only some hunks of a file. "Shared with parts" lists the other parts that take hunks of the same file.
- **Source commits**: the commits that touch the file for this part. A commit can touch hunks of several parts. Read the patch.

The file lists of Parts 1-21 come from the review at `7a69872`. Later commits add hunks to some of these files. Parts 22-42 own those hunks. The mixed-file table in section 7 lists all owners of each file at `099b6a9`.

A new file can have hunks in later parts. The first part that owns the file adds its text. Later parts add their hunks. If the first part cannot compile with the final text, take the version of the commit that matches the part.

"Add on target" means that the row needs new work on the target. The source has no ready patch for it. Stage S3 needs such work: tests that use mappers that `main` supports.

Read-only commands (the source commit is fixed):

```sh
git diff 7551dcd..099b6a9 -- <path>                             # all changes of one file
git log --reverse --format="%h %s" 7551dcd..099b6a9 -- <path>   # commits that touch the file
git show <commit> -- <path>                                     # one commit, one file
git show 099b6a9:<path>                                         # final text of a file
git diff --stat 7551dcd..099b6a9                                # file and line counts
```

### Helpers of the refactor commit

Commit `099b6a9` replaced repeated code with shared helpers in many files. A helper is often defined in one part and called by hunks of several parts. Use these rules:

- The first stage whose hunks call a helper adds the helper (Add on target). Later stages reuse it.
- A helper in a file that the branch adds goes with the part that adds that file.
- A helper in a file of `main` goes with the first stage that calls it. The table below lists these helpers.
- Do not change the code of `main` only to call a new helper. Change a line of `main` only when a stage also changes that line for its own behavior.

| File (exists on `main`) | Helpers that `099b6a9` adds |
|-------------------------|-----------------------------|
| `internal/arch/m6502/m6502.go` | The opcode constants (`opcodeLdaImmediate` and others), `absoluteStoreOffset`, `isEvidencedOpcode`, `relativeBranchTarget` |
| `internal/arch/m6502/banking.go` | `entryKind`, `knownCode`, `hintedCode`, `returnSite.callAddress`, `stopAt` |
| `internal/arch/m6502/banking_cpu.go` | `knownByte.possibleValues` |
| `internal/disasm/banks.go` | `requeueEntry`, `parsedEntryTypes` |
| `internal/mapper/layout.go` | `Snapshot.withUnknownRegisters`, `Snapshot.keepRegisters`, `Snapshot.withKnownRegisters`, `resolveRegister` |
| `internal/mapper/mmc1.go`, `internal/mapper/mmc3.go` | `mmc1BankSize`, `mmc3BankSize`, the function `mmc3DataTarget` |
| `internal/mapper/model.go` | `minPRGSize`, `checkPRGSize`, `checkSubmapper`, `submapper` |
| `internal/mapper/simple.go` | `upperRegister`, `simpleModel.fixedWindows`, the fields `registerMask` and `registerBase` (they replace `registerStart`) |
| `internal/mapper/trace.go` | `mappingWindowSize` |
| `internal/vars/vars.go` | `memoryAccess` |
| `internal/disasm/banks_test.go` | `newBankedCartridge`, `newNROMCartridge`, `newTestViewAnalysis`, `mmc2Mapper` |
| `internal/disasm/disasm_test.go` | `newNESTestProgram` |
| `internal/mapper/mapper_test.go` | `newTestMapper` |

Other helpers of `099b6a9` are in files that the branch adds, for example `samePageNext` and `samePagePrevious` in `banking_memory.go`, `isStackRAM` in `banking_stack.go`, `branchTarget` in `banking_branch.go`, `precedingInstructions` and `callbackRAMPointer` in `callback.go`, and `readSplitTableEntry`, `contiguousCode`, and `directStore` in `split_table.go`. Use `git grep -n '^func <name>' 099b6a9` to find the file of a helper.

## 6. Parts

### Parts from the review of 2026-10-24

The file lists of these parts come from source `7a69872`. Later hunks in the same files belong to Parts 22-42.

#### Part 1: Quality measurement library

Stage: S2 (`flow.go`, `missed.go`, `physical.go`, `quality.go`, and their tests), S12 (`compare.go`, `overlap.go`, `sample.go`, `views.go`, and their tests).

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

Add the package `internal/quality`. It counts suspicious instructions: BRK, decimal mode, unofficial opcodes, hardware accesses that no register allows, ROM writes, bad branch targets, and code written as data. It scans data for possible missed code. Stage S2 merges the signal files with the `-quality` hunks of Part 20, so the package has a caller. S2 has no `Report.Warnings`, no `Warning` type, and no `Report.Coverage`, because only the coverage code reads them. Stage S12 adds the coverage files: they measure coverage against an execution sample and compare two measurements. Take `internal/mapper/expansion.go` and the GTROM register constants in S2 (Add on target: the GTROM constants come from `gtrom.go` of Part 38a). `internal/mapper/instruction_location.go` belongs to S12.

**Focused check.**

```sh
go vet ./internal/quality
go test ./internal/quality
```

**Exit condition.** The package builds and its tests pass in the S2 candidate. Only the pipeline imports it.

#### Part 2: Emulation recorder and nesgoemu dependency

Stage: S12. The measurement branch has this part from the start (see section 3).

| File | Change | Source commits |
|------|--------|----------------|
| `go.mod` | Hunks | 39c8daa, 0659a98, c1f70de, 92ac6f9 |
| `go.sum` | Hunks | 39c8daa, 0659a98, c1f70de, 92ac6f9 |
| `internal/emulation/emulation.go` | New file: Package emulation runs a NES program in an emulator and records where its code starts in each PRG mapping | 39c8daa, 0659a98, d81ad58 |
| `internal/emulation/emulation_test.go` | New test files | 39c8daa, 0659a98, c1f70de, 2dcfde3, d81ad58 |

Add the package `internal/emulation`. It runs a NES program in `nesgoemu` for a number of frames with four input scripts. It records the executed opcodes, the executed operands, and the CPU windows where each run changed the PRG mapping. Add the `nesgoemu` requirement to `go.mod`. At `099b6a9` the pin is `v0.0.0-20261027004052-fd5bc4174b48`. The measurement branch uses `v0.0.0-20261103051526-30a961334786`. The source has no `replace` line. Commit 39c8daa added a local `replace` line and commit 0659a98 removed it. Do not copy the `go.mod` hunk of 39c8daa. Take the final `internal/emulation` package, including the operand views of Part 26. At `099b6a9` the operand view code is in `emulation.go` (`withoutCode`).

**Focused check.**

```sh
go mod tidy && git diff --exit-code go.mod go.sum   # compare with the source files
go test ./internal/emulation
```

**Exit condition.** The package tests pass. `go.mod` has the pinned requirement and no `replace` line. `go mod tidy` makes no change. Only the pipeline imports `emulation`.

#### Part 3: Stop tracing at KIL opcodes

Stage: S1.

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

#### Part 4: Mapper register-state model

Stage: S4.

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
| `internal/mapper/mapper_test.go` | The `newTestMapper` helper | 099b6a9 |

Extend the `mapper` package so that a register can be unknown, inherited from the caller, bound to the value of one caller, or guessed. Add power-on state, state joins (`Widen`), `Inherit`, `Compose`, `Bind`, `ResolveState`, `ResolveGuess`, `ResolveBound`, `CommonState`, and read-dependency queries. Change the model interface to return `windowSet` values and to report bank registers, write reads, and read registers. This removes allocations from ROM reads. Map windows that unknown registers select to a void bank, so that references to them print as numbers. Change only the mapper package. Do not remove `Trace` here. Part 8 removes it. The S4 option B probe showed that this part does not change the output of the old mappers: `main` explores only known seeds, so unknown and void banks do not occur. Stage S4 takes this part with the new boards, because the boards are the visible improvement.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestReadDependenciesMatchBankEnumeration|TestReadDependenciesDoNotAllocate|TestRAMAndIOHaveNoPRGBankDependencies|TestReadSnapshotDoesNotAllocate)$'
```

**Exit condition.** The whole module builds. Existing tests of the target pass unchanged. The new mapper tests pass. No package outside `internal/mapper` and `internal/offset` changes.

#### Part 5: Boards with a PRG latch: mappers 11, 30, 34, and 66

Stage: S4.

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

Stage: S4.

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

Stage: S9.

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

**Stage note.** A probe of 2026-10-27 showed that this part changes MMC1 and MMC3 output on the `main` engine. `$A001` writes become register writes. The MMC1 output of "720 Degrees" becomes worse. Merge this part in S9 together with Part 12, which uses the RAM permissions. Keep the RAM hunks out of the S4 candidate.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestRAMPermissions|TestMMC1RAMEnableDoesNotChangePRGBank|TestSNROMRAMEnableUsesCHRRegisters|TestCartridgeRAMSize|TestCartridgeRAMMirrors)$'
```

**Exit condition.** The new RAM tests pass. `ram_modes_test.go` uses view types, so Part 8 owns it. The whole module builds.

#### Part 8: Bank-view exploration contract

Stage: S5.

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

**Stage note.** The S5 probe (39c8daa without emulation) built and passed the tests. Its quality measurement (section 1) shows large coverage gains on MMC1, MMC3, and AxROM. The UNROM ROM "1943" fell from 98.0% to 68.3%. Find the cause before the stage merges. Fix it, or record the user's acceptance in the progress record.

**Pipeline tests added here (Add on target).** `internal/pipeline/mmc2_test.go`, `colordreams_test.go`, and `unrom512_test.go` come from commits of Parts 5 and 6, and they run the full exploration. Run each on the candidate. If one fails, move it to the first later part where it passes.

**Focused check.**

```sh
go build ./...
go test ./internal/mapper -run '^(TestRAMModesPreservePermissionsAndROMState|TestRAMModesKeepKnownControls|TestSNROMRAMModesUseRequiredCHRControls|TestResolvedUnknownBanksRemainGuesses|TestCallStateKeepsBankGuesses|TestBoundReadRegisters|TestViewHandlersRequireKnownBanks|TestSpeculativeViewEntriesKeepStrongerEvidence|TestGuessedViewEntriesCanBecomeKnown|TestResolveBoundMarksUnknownCallerBanksAsGuesses|TestForgetGuessesKeepsCallerRegister|TestWidenKeepsCallerRegister)$'
go test ./internal/pipeline -run '^(TestColorDreamsBankSwitchOutput|TestColorDreamsSubmapperBankSwitch|TestMMC2AndMMC4BankSwitchOutput|TestUNROM512BankSwitchOutput)$'
# internal/disasm/merge_test.go also has test functions for parts 9, 18: select the functions that match the hunks of this part
```

Run the full `./internal/pipeline` tests. They exercise the output of every assembler.

**Exit condition.** The module builds. `make test` passes on the target with the three changed expectations. The reassembly checks of the pipeline tests pass.

#### Part 9: Bank origin selection

Stage: S6.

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

Stage: S7.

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

#### Part 11: Bank register state in the 6502 flow model

Stage: S8.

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

Stage: S9.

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

#### Part 13: Split indirect jump tables

Stage: S3.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks (shared with parts 5, 6, 11, 12, 14, 15, 16, 18) | 78ad449 |
| `internal/arch/m6502/jumpengine.go` | Hunks (shared with parts 14, 15, 16, 17) | 78ad449 |
| `internal/arch/m6502/split_table.go` | New file: followSplitJumpTable recognizes two indexed loads that write the pointer of an indirect jump | 78ad449 |
| `internal/arch/m6502/split_table_test.go`<br>`internal/disasm/split_table_test.go`<br>`internal/pipeline/split_table_test.go` | New test files | 78ad449 |

The S3 probe showed that this part works on `main` without bank views. Its tests use mapper 9. Change them to a mapper that `main` supports (Add on target), and add an NROM pipeline test. Follow an indirect `JMP` that reads its target from two arrays: one for low bytes and one for high bytes. Both indexed loads must use the same index register. The distance between the arrays limits the scan to 256 entries. The arrays stay byte data in the output.

**Focused check.**

```sh
go build ./...
go test ./internal/arch/m6502 -run '^(TestSplitTableSources|TestSplitTableSourcesRejectsOtherCode|TestSplitTableContains)$'
go test ./internal/disasm -run '^(TestSplitJumpTable|TestSplitJumpTableBounds)$'
go test ./internal/pipeline -run '^(TestSplitJumpTableOutput)$'
```

**Exit condition.** The module builds. The split-table tests pass. The output reassembles.

#### Part 14: Inline call operands

Stage: S3 (14a), S10 (14b).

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

**Split for staging.** Part 14a (S3) takes `inline_call.go`, the `internal/jumpengine` hunks, the `internal/arch/m6502/jumpengine.go` hunk, and the static tests. Part 14b (S10) takes the `banking.go` hunks, `banking_probe.go`, and `plausible_inline_test.go`. The S3 probe showed that 14a works on `main`. Change its tests to mappers that `main` supports (Add on target).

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

Stage: S3 (15a), S10 (15b).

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

**Split for staging.** Part 15a (S3) takes `rts_table.go`, the `jumpengine.go` and `m6502.go` hunks, and the static tests. The `jumpengine.go` hunk splits the function into `checkForJumpEngineExit` and `checkForIndirectJumpEngine`. Part 15b (S10) takes the `banking.go` and `banking_stack.go` hunks and the `banking_stack_test.go` hunks. The S3 probe showed that 15a works on `main`. Change its tests to mappers 2 and 7 (Add on target), and add an NROM pipeline test.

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

Stage: S10.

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

Stage: S10.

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

#### Part 18: Executed-code retention and operand labels

Stage: S12.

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

Stage: S12.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/options.md` | Hunks (shared with parts 20) | 39c8daa |
| `internal/cli/cli.go` | Hunks | 39c8daa |
| `internal/options/options.go` | Hunks (shared with parts 20) | 39c8daa |

Stage S12 takes this part together with Parts 18, 26, and 27. Add the `hinted` subtest of `TestQualityExecutionSample` and `TestProtectedOperandBranchRoundTrip` here, because they need `-emulate`. `main` has no `internal/disasm/executed.go` before this stage. The measurement branch has a shim of this file. Replace the shim in this stage.

Add the option `-emulate <frames>`. The disassembler runs the emulator before the bank exploration. It passes the executed code starts as hints (`ExplorationHints.Emulated`) and prefers emulated bank origins. The option documentation in `docs/options.md` lists the supported mappers. Also take these hunks from `internal/disasm/banks.go` (`emulationHints`, `emulationTimeout`) and from `internal/mapper/trace.go` (the `Emulated` field of `ExplorationHints`) with their uses in `view.go` and `banking.go`. The source commits are 39c8daa, c225ff8, and 0659a98. The generated file list cannot separate these hunks from Part 8.

**Focused check.**

```sh
go build ./...
# the tests for this part are hunks of shared test files: run the tests of the touched packages
go test ./internal/arch/m6502 ./internal/disasm ./internal/mapper ./internal/pipeline
```

**Exit condition.** The module builds. A run with `-emulate` and without it both reassemble a banked test ROM. The CLI help shows the option.

#### Part 20: The `-quality` and `-quality-frames` options

Stage: S2 (`-quality`), S12 (`-quality-frames`).

| File | Change | Source commits |
|------|--------|----------------|
| `docs/options.md` | Hunks (shared with parts 19) | bf0a4f3, d81ad58, 664c2b3, 2f79ee2, 5a99529, 6c373a4 |
| `internal/options/options.go` | Hunks (shared with parts 19) | bf0a4f3 |
| `internal/pipeline/pipeline.go` | Hunks | 39c8daa, bf0a4f3 |
| `internal/pipeline/quality.go` | New file | bf0a4f3 |
| `internal/pipeline/quality_test.go` | New test files | bf0a4f3, 0044aba |

Stage S2 adds the option `-quality`. The pipeline writes the quality report to stderr. `internal/cli` needs no change, because the flags come from the struct tags. S2 has no `internal/pipeline/quality.go`: the pipeline calls `quality.Analyze` directly. S2 writes its own `internal/pipeline/quality_test.go` (`TestQualityReport`), because the source tests need an execution sample.

The measurement branch and stage S12 add the option `-quality-frames <frames>`. With this option, the pipeline runs the emulator for the sample and does not add hints to the analysis. The option fails for a non-NES system and for `-binary`. Leave the `Emulate` and `EmulateFrames` lines of `internal/options/options.go` for Part 19. Leave the `hinted` subtest of `TestQualityExecutionSample` and `TestProtectedOperandBranchRoundTrip` for Part 19. The measurement branch has a 25-line `internal/disasm/executed.go` shim. Its `ExecutedCode`, `ExecutedViews`, and `ExecutedOperandViews` return nil, and `HasExecutionHints` reports whether a Code/Data Log is set.

**Focused check.**

```sh
# Stage S2
go build ./...
go test ./internal/quality
go test ./internal/pipeline -run '^TestQualityReport$'
# Measurement branch and stage S12
go test ./internal/quality ./internal/emulation
go test ./internal/pipeline -run '^(TestQualityExecutionSample|TestQualitySamplingRequiresNESCartridge)$'   # without the hinted subtest
```

**Exit condition.** The module builds. The pipeline quality tests pass. In S2, `-quality` prints the report and `go list -deps ./...` does not list `nesgoemu`. On the measurement branch and in S12, `-quality-frames` with `-binary` returns an error.

#### Part 21: Documentation and final audit

Stage: S20.

Make the user documentation match the code. See "Documentation faults to fix" below. Then compare the merged target with the source commit.

**Documentation faults to fix.**

| Fault | Evidence | Status |
|-------|----------|--------|
| `docs/mappers.md` said the pinned emulator has no mapper 34 hints. | Commit 92ac6f9 and the directory `mapperdb/bnrom` in the pinned module. | Fixed in the working tree after the review date. The new test `TestRunRecordsBNROMBankChange` passes (at `099b6a9` it is the BNROM row of `TestRunRecordsLatchBankChange`). It covers BNROM only. NINA-001 emulation is not tested. |
| `docs/options.md` listed the emulator mappers without 34 and 66. | The pinned catalog has `gxrom` and `bnrom`. `TestRunRecordsGxROMBankChange` exists (at `099b6a9` it is the GxROM row of `TestRunRecordsLatchBankChange`). | Fixed in the working tree after the review date. |

Commit `6e7f614` committed these three edits. They are in the source now.

| Fault (2026-10-27) | Evidence | Status |
|-------|----------|--------|
| `docs/options.md` lists the emulator mappers without 79. | The pinned catalog has `mapperdb/nina003`. Commit 88ba32e added `TestRunRecordsNINA003BankChanges`. | Open |
| `docs/mappers.md` has no row for mapper 232 (Quattro). | `internal/mapper/model.go` maps 232 to `quattroLayout`. | Open |
| `docs/mappers.md` says "Mapper 232 outer banks require a separate model". | Commit ed87e02 added that model. | Open |

**Focused check.**

```sh
git diff --check
git diff <fixed-source> <target-after-S19> --stat   # expect only the documentation fixes
make build test lint
```

**Exit condition.** The final tree equals the fixed source commit except for the listed documentation fixes and the held work of S19. The planning documents are removed.

### Parts from the update of 2026-10-27

The file lists of these parts come from the commits `7a69872..b9f18ac`. The refactor commit `099b6a9` changes hunks in many of these files. Section 5 tells how to extract its helpers. The focused checks use the test names of `099b6a9`.

#### Part 22: Mapper 180: inverted UNROM

Stage: S4. Requires parts: 4, 5. Source commits: 74740f3.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 74740f3 |
| `internal/mapper/model.go` | Hunks | 74740f3 |
| `internal/mapper/simple.go` | Hunks | 74740f3 |
| `internal/mapper/inverted_unrom_test.go`<br>`internal/pipeline/inverted_unrom_test.go` | New test files | 74740f3 |

Add the PRG model for mapper 180. The first 16 KiB stay fixed at `$8000`. Writes select the 16 KiB bank at `$C000` with AND bus conflicts. The upper bank is unknown at power-on. The pinned emulator has a catalog entry for mapper 180, so Part 19 also gives hints for it.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/mapper -run '^(TestInvertedUNROMKeepsFirstBankFixed|TestInvertedUNROMBusConflictsAndInputs|TestInvertedUNROMRejectsUnsupportedBoards)$'
go test -count=1 ./internal/pipeline -run '^(TestInvertedUNROMBankOutput)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 23: Mapper 71: Camerica and Fire Hawk

Stage: S4. Requires parts: 4, 5. Source commits: 344eff0.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 344eff0 |
| `internal/mapper/camerica.go` | New file | 344eff0 |
| `internal/mapper/model.go` | Hunks | 344eff0 |
| `internal/mapper/camerica_test.go`<br>`internal/pipeline/camerica_test.go` | New test files | 344eff0 |

Add the Camerica PRG model (mapper 71). NES 2.0 submapper 1 selects the Fire Hawk board. Writes below `$C000` do not change PRG. The model rejects other submappers and unsupported PRG sizes.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/mapper -run '^(TestCamericaBankWritesKeepLastBankFixed|TestCamericaHasNoBusConflicts|TestCamericaFireHawkBoard|TestCamericaRejectsUnsupportedBoards)$'
go test -count=1 ./internal/pipeline -run '^(TestCamericaBankOutput|TestCamericaEmulationOutput)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 24: Mapper 79: NINA-003 and NINA-006

Stage: S4. Requires parts: 4, 5. Source commits: 2d3311e.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 2d3311e |
| `internal/mapper/model.go` | Hunks | 2d3311e |
| `internal/mapper/nina003.go` | New file | 2d3311e |
| `internal/mapper/nina003_test.go`<br>`internal/pipeline/nina003_test.go` | New test files | 2d3311e |

Add the PRG model for mapper 79. Bit 3 of writes to the ports that match `$4100` under mask `$E100` selects a 32 KiB bank. The board has no bus conflicts.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/mapper -run '^(TestNINA003RegisterDecoding|TestNINA003BankBits|TestNINA003RejectsUnsupportedLayout)$'
go test -count=1 ./internal/pipeline -run '^(TestNINA003BankSwitchOutput)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 25: Single PRG bank boards map at power-on

Stage: S4. Requires parts: 4, 5, 24. Source commits: 72873f0.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/mapper/simple.go` | Hunks | 72873f0 |
| `internal/mapper/single_bank_test.go` | New test files | 72873f0 |

A board with only one PRG bank gets one fixed mapping at power-on. Such a cartridge then uses the unbanked analysis, like NROM. The test uses mapper 79. If Part 24 is not on the target, change the test to another board.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/mapper -run '^(TestSinglePRGBankMapsBeforeControlWrite|TestMultiplePRGBanksNeedAControlWrite)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 26: Execution evidence at CPU addresses and quality report extensions

Stage: S12. Requires parts: 1, 2, 18, 19, 20. Source commits: 3a84c43, 556d969, c3035b9, 97afbdc, b082c34, e7bb76e.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/options.md` | Hunks | 97afbdc, 3a84c43, 556d969, e7bb76e, b082c34 |
| `internal/disasm/banks.go` | Hunks | 3a84c43, c3035b9 |
| `internal/disasm/executed.go` | Hunks | 3a84c43, 556d969, c3035b9 |
| `internal/emulation/emulation.go` | Hunks (at `099b6a9` also the operand view code of the deleted `operand_views.go`) | 3a84c43, c3035b9, 099b6a9 |
| `internal/jumpengine/jumpengine.go` | Hunks | e7bb76e |
| `internal/mapper/instruction_location.go` | New file | 3a84c43 |
| `internal/pipeline/quality.go` | Hunks | 3a84c43, c3035b9 |
| `internal/quality/compare.go` | Hunks | 97afbdc, 3a84c43, b082c34, c3035b9 |
| `internal/quality/executed_views.go` | New file | 3a84c43, c3035b9 |
| `internal/quality/operand_views.go` | New file | c3035b9 |
| `internal/quality/output_issues.go` | New file | b082c34 |
| `internal/quality/sample.go` | Hunks | 3a84c43, b082c34, c3035b9 |
| `internal/emulation/operand_views_test.go`<br>`internal/jumpengine/executed_test.go`<br>`internal/mapper/instruction_location_test.go`<br>`internal/pipeline/executed_table_test.go`<br>`internal/quality/compare_overlap_test.go`<br>`internal/quality/executed_views_test.go`<br>`internal/quality/operand_views_test.go`<br>`internal/quality/output_issues_test.go` | New test files | 3a84c43, 97afbdc, b082c34, c3035b9, e7bb76e |
| `internal/disasm/executed_test.go`<br>`internal/emulation/emulation_test.go`<br>`internal/pipeline/quality_test.go` | Test hunks for this part | 3a84c43, 556d969, c3035b9 |

Execution samples record the CPU address of each executed opcode and operand. The quality report measures decoded, raw, and missing CPU views, operand conflicts, raw overlaps, and the output at lost sample locations. Executed-opcode priority applies only at the recorded CPU address. A jump-engine table stops at an executed opcode. Stage S12 takes all of this part. The measurement branch already has the `internal/quality` files and the `internal/emulation` hunks.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/emulation -run '^(TestRunKeepsOperandAtAnotherCPUAddress|TestMergeOperandViewsUsesAllExecutedCPUAddresses|TestOperandViewsUseMappedBytesAcrossWindows)$'
go test -count=1 ./internal/jumpengine -run '^(TestTableEntryStopsAtExecutedCode)$'
go test -count=1 ./internal/mapper -run '^(TestInstructionLocationOrder)$'
go test -count=1 ./internal/pipeline -run '^(TestExecutedCodeEndsInferredTable)$'
go test -count=1 ./internal/quality -run '^(TestCompareReviewsRawOverlapChanges|TestCompareRawOverlapsNormalizesWithoutMutation|TestMeasureRequiresExecutedCPUAddress|TestMeasureKeepsRawExecutedView|TestCompareDetectsExecutedViewLoss|TestCompareDetectsRawExecutedViewLoss|TestCompareRequiresSameExecutedViews|TestExecutedViewsPreservePhysicalBanks|TestWriteExecutedViewsReturnsErrors|TestOperandConflictsKeepExecutedCPUAddress|TestOperandViewSurvivesOpcodeAtAnotherAlias|TestOperandViewsKeepOverlappingCode|TestCompareRequiresSameOperandViews|TestWriteOperandViewsReturnsEvidenceAndErrors|TestOutputIssuesDescribeOwningRecords|TestOutputIssuesRequireTheExecutedView|TestOutputIssuesKeepPhysicalOnlySamplesSeparate|TestOutputIssuesDoNotExtendRecordsAcrossBanks|TestOutputIssuesBoundBytesAtTheSampledStart|TestCompareKeepsOutputEvidenceForEachLoss|TestCompareExplainsAViewLossWhenAnAliasStillDecodes|TestWriteOutputIssuesBoundsExamplesAndReturnsErrors)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 27: Emulator hints for mappers 71 and 79

Stage: S12. Requires parts: 2, 19, 23, 24, 26. Source commits: eb1af37, 88ba32e.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | eb1af37 |
| `docs/options.md` | Hunks | eb1af37 |
| `go.mod` | Hunks | eb1af37, 88ba32e |
| `go.sum` | Hunks | eb1af37, 88ba32e |
| `internal/emulation/camerica_test.go`<br>`internal/emulation/nina003_test.go` | New test files | 88ba32e, eb1af37 |
| `internal/pipeline/camerica_test.go` | Test hunks for this part | eb1af37 |

The measurement branch already pins the `nesgoemu` version. This part adds the recorder tests for mappers 71 and 79 and the documentation of their hints. It also adds the pipeline test of Camerica emulation output.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/emulation -run '^(TestRunRecordsCamericaBankChange|TestRunRecordsNINA003BankChanges)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 28: Output record fixes

Stage: S5 (8ce02c6), S7 (9c27c55). Requires parts: 8, 10. Source commits: 9c27c55, 8ce02c6.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/disasm/banks.go` | Hunks | 8ce02c6 |
| `internal/disasm/code.go` | Hunks | 9c27c55 |
| `internal/mapper/processor.go` | Hunks | 9c27c55 |
| `internal/disasm/branch_reference_test.go`<br>`internal/disasm/merge_test.go`<br>`internal/mapper/processor_test.go` | Test hunks for this part | 8ce02c6, 9c27c55 |

A stale branch reference cannot turn raw bytes or an operand into an instruction (9c27c55). When the merge splits a bank at a label, it keeps overlapping records intact (8ce02c6). Commit 8ce02c6 needs only Part 8. Commit 9c27c55 needs Part 10. Its `internal/mapper/processor.go` hunk applies to `main` alone.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/disasm ./internal/mapper   # no new test file: run the touched packages
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 29: Evidence for inferred entries

Stage: S10. Requires parts: 10, 16. Source commits: 00bee78, 4163b6e, 30a607a.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 30a607a |
| `internal/arch/m6502/callback.go` | Hunks | 00bee78, 4163b6e |
| `internal/arch/m6502/direct_entry.go` | New file | 00bee78 |
| `internal/arch/m6502/inferred_fill.go` | New file | 4163b6e, 30a607a |
| `internal/disasm/parser.go` | Hunks | 30a607a |
| `internal/arch/m6502/direct_entry_test.go`<br>`internal/arch/m6502/inferred_fill_test.go`<br>`internal/disasm/inferred_table_test.go` | New test files | 00bee78, 30a607a, 4163b6e |
| `internal/disasm/unexplored_call_test.go` | Test hunks for this part | 00bee78, 4163b6e |

Accept an inferred entry at an unofficial opcode when a parsed JSR, JMP, or branch encodes that target. Reject inferred entries and guessed table entries that point into an erased tail of 256 or more `$FF` bytes, unless other evidence exists.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestDirectTransferTargetRequiresEncodedDestination|TestLooksErasedTail)$'
go test -count=1 ./internal/disasm -run '^(TestSpeculativeTableEntryDoesNotTraceErasedROM)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 30: Bank-view parse order and speculative return checks

Stage: S9. Requires parts: 10, 12. Source commits: a12be1b, ed00410, a1cf042.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | a12be1b, ed00410, a1cf042 |
| `internal/arch/m6502/banking.go` | Hunks | a1cf042 |
| `internal/disasm/banks.go` | Hunks | ed00410 |
| `internal/disasm/banks_entries.go` | Hunks | a12be1b, ed00410 |
| `internal/arch/m6502/banking_return_test.go`<br>`internal/disasm/banks_entries_test.go` | Test hunks for this part | a12be1b, a1cf042, ed00410 |

Known code from earlier rounds stays, also at the state limit. The parser reads mapped entries first, then parses each call to completion, so a late call target cannot divide an operand. A return into another bank from a guessed path needs a code probe.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 ./internal/disasm   # no new test file: run the touched packages
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 31: RAM join performance

Stage: S9. Requires parts: 12. Source commits: c27a34b, 319b2b0.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking_ram_values.go` | Hunks | c27a34b, 319b2b0 |
| `internal/arch/m6502/banking_ram_values_test.go` | New test files | 319b2b0, c27a34b |

State joins reuse shared RAM pages and skip a join when RAM did not change. This decreases time and memory. The output does not change.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestRAMValuesJoinAcrossPages)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 32: Inline readers, branch conditions, and computed RTS targets

Stage: S13. Requires parts: 11, 12, 14, 15, 23. Source commits: 1aa203f, 412c571, 9bc307a.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 1aa203f, 412c571, 9bc307a |
| `internal/arch/m6502/banking.go` | Hunks | 1aa203f, 412c571 |
| `internal/arch/m6502/banking_branch_condition.go` | New file | 412c571 |
| `internal/arch/m6502/banking_branch_paths.go` | Hunks | 1aa203f |
| `internal/arch/m6502/banking_cpu.go` | Hunks | 412c571 |
| `internal/arch/m6502/banking_precise_loop.go` | New file | 1aa203f |
| `internal/arch/m6502/banking_ram_inputs.go` | Hunks | 1aa203f |
| `internal/arch/m6502/banking_stack.go` | Hunks | 1aa203f, 9bc307a |
| `internal/arch/m6502/banking_stack_inputs.go` | New file | 9bc307a |
| `internal/arch/m6502/banking_word_helper.go` | New file | 1aa203f |
| `internal/arch/m6502/banking_branch_condition_test.go`<br>`internal/arch/m6502/banking_counter_loop_test.go`<br>`internal/arch/m6502/banking_inline_reader_test.go`<br>`internal/arch/m6502/banking_stack_inputs_test.go`<br>`internal/arch/m6502/banking_word_helper_test.go`<br>`internal/pipeline/inline_reader_test.go` | New test files | 1aa203f, 412c571, 9bc307a |
| `internal/arch/m6502/banking_ram_inputs_test.go` | Test hunks for this part | 1aa203f |

A helper that pulls its JSR frame resumes the caller at the computed address. Reader and counter loops keep up to 16 paths for each origin. Word helpers in RAM request their inputs. Complementary branches on a known path cannot both fall through. An RTS target that two local pushes build requests the caller registers. The pipeline test uses mapper 71 (Part 23).

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestBranchFactChecksTheCurrentOpcode|TestExploreAdjacentBranchConditions|TestExploreBranchTargetKeepsTestedCondition|TestExploreInstructionClearsBranchCondition|TestExploreGuessedBranchKeepsUncertainAlignment|TestCounterLoopKeepsUnmodifiedCallerPointer|TestCounterPathStaysInItsCallFrame|TestComparedCounterKeepsCallerPointerAcrossLongRAMLoop|TestCounterPathsKeepAllByteValues|TestCounterLoopUsesVariableWriteAddresses|TestInlineReaderResumesAfterTerminatedData|TestConsumedReturnCannotResumeOutsideROM|TestInlineReaderUsesRAMArithmeticHelper|TestExploreComputedRTSRequestsRegisterInputs|TestRAMHelperKinds)$'
go test -count=1 ./internal/pipeline -run '^(TestInlineReaderBankOutput)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 33: Table dispatch extensions and ROM-table callbacks

Stage: S11. Requires parts: 12, 13, 16, 24, 30. Source commits: d079d31, 46c689c, 4063934, 3b88474, 5bf86d9, 43071a1.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | d079d31, 4063934, 46c689c |
| `internal/arch/m6502/banking.go` | Hunks | 43071a1 |
| `internal/arch/m6502/banking_data_pointer.go` | New file | 43071a1 |
| `internal/arch/m6502/banking_split_bank.go` | New file | 4063934 |
| `internal/arch/m6502/banking_split_interleaved.go` | New file | 4063934, 3b88474 |
| `internal/arch/m6502/banking_split_table.go` | Hunks | 4063934, 3b88474 |
| `internal/arch/m6502/banking_step_dispatch.go` | New file | 3b88474 |
| `internal/arch/m6502/callback.go` | Hunks | 46c689c |
| `internal/arch/m6502/callback_table.go` | New file | 46c689c |
| `internal/arch/m6502/split_table.go` | Hunks | d079d31, 3b88474, 5bf86d9 |
| `internal/arch/m6502/stepped_table.go` | New file | 3b88474, 5bf86d9 |
| `internal/disasm/banks_entries.go` | Hunks | 4063934 |
| `internal/arch/m6502/banking_data_pointer_bounds_test.go`<br>`internal/arch/m6502/banking_data_pointer_test.go`<br>`internal/arch/m6502/banking_split_bank_test.go`<br>`internal/arch/m6502/banking_split_interleaved_test.go`<br>`internal/arch/m6502/banking_step_dispatch_source_test.go`<br>`internal/arch/m6502/banking_step_dispatch_test.go`<br>`internal/disasm/callback_table_test.go`<br>`internal/pipeline/interleaved_table_test.go`<br>`internal/pipeline/stepped_table_test.go` | New test files | 3b88474, 4063934, 43071a1, 46c689c, 5bf86d9 |
| `internal/arch/m6502/jumpengine_context_test.go`<br>`internal/disasm/banks_entries_test.go`<br>`internal/disasm/split_table_test.go` | Test hunks for this part | 4063934, 5bf86d9, d079d31 |

A split table can read bytes that are already decoded as code. A split dispatch with an unknown table bank tries each bank. The analysis follows interleaved word tables, stepped pointer tables, and high-byte-first tables. It infers callbacks that code stores from ROM tables. It keeps the selected word of a bounded ROM data pointer table. The static parts (d079d31, 5bf86d9, and the static path of 3b88474) also help unbanked ROMs. No probe has extracted them alone.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestGuessedDataPointerDoesNotScanTables|TestTableDataPointerRequiresBoundedIndex|TestTableDataPointerStopsAtInvalidWord|TestTableDataPointerStoreOrderAndMirrors|TestTablePointerDataRead|TestDataPointerPathsKeepAllIndexes|TestTableDataPointerDispatch|TestExploreSplitDispatchWithUnknownDataBank|TestSplitDataBankKeepsDispatcherMapping|TestSplitDataBankResolvesUnknownTargetBank|TestGuessedDispatcherDoesNotGuessDataBanks|TestExploreInterleavedDispatchTargets|TestInterleavedDispatchRequiresAlignedIndex|TestInterleavedDispatchStopsAtTargetCode|TestGuessedDispatcherDoesNotInferWordTargets|TestSteppedPointerTableSources|TestSteppedPointerTableRejectsInvalidCode|TestSteppedPointerTableUsesPointerPageWrap|TestSteppedDispatchJoinsEntryIndexes|TestSteppedDispatchRequiresIndexParity|TestSteppedDispatchUsesFinalIndex|TestSteppedDispatchStopsAtReachedInstruction|TestSteppedDispatchKeepsCallerRAM)$'
go test -count=1 ./internal/disasm -run '^(TestInterruptCallbackStoredFromROMTable|TestCallbackROMTableRequiresAlignedIndex|TestCallbackROMTableKnownIndexSkipsInvalidPrefix|TestCallbackROMTableSupportsOddAlignment|TestCallbackROMTableRequiresCodeUse|TestCallbackROMTablePointerRAM)$'
go test -count=1 ./internal/pipeline -run '^(TestInterleavedJumpTableLoadVariants|TestInterleavedJumpTableRequiresAlignedIndex|TestInterleavedJumpTableOutput|TestInterleavedJumpTableStopsAtReachedCode|TestSteppedJumpTableOutput|TestSteppedJumpTableRequiresAlignment)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 34: Caller RAM sources and value precision

Stage: S14. Requires parts: 32, 33. Source commits: 064a89d, 2f4316c, 52436fc, a68aa35, 36d9ea0, 4e87fa6, a8d8777.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 064a89d |
| `internal/arch/m6502/banking.go` | Hunks | 064a89d |
| `internal/arch/m6502/banking_carry.go` | Hunks | 4e87fa6 |
| `internal/arch/m6502/banking_cpu.go` | Hunks | 064a89d, 36d9ea0 |
| `internal/arch/m6502/banking_cpu_equal.go` | Hunks | 064a89d |
| `internal/arch/m6502/banking_indexed_mapper.go` | Hunks | 064a89d |
| `internal/arch/m6502/banking_indexed_source.go` | New file | 064a89d |
| `internal/arch/m6502/banking_known_add.go` | New file | 36d9ea0 |
| `internal/arch/m6502/banking_loop.go` | Hunks | 064a89d |
| `internal/arch/m6502/banking_mapper_inputs.go` | New file | 064a89d |
| `internal/arch/m6502/banking_memory.go` | Hunks | 2f4316c, 52436fc, a8d8777 |
| `internal/arch/m6502/banking_partial_adc.go` | New file | 4e87fa6 |
| `internal/arch/m6502/banking_precise_loop.go` | Hunks (file added by another part) | 064a89d |
| `internal/arch/m6502/banking_ram.go` | Hunks | 064a89d, 52436fc |
| `internal/arch/m6502/banking_ram_inputs.go` | Hunks | 064a89d |
| `internal/arch/m6502/banking_rom_input.go` | New file | 064a89d |
| `internal/arch/m6502/banking_split_table.go` | Hunks | 064a89d |
| `internal/arch/m6502/banking_stack.go` | Hunks | a68aa35 |
| `internal/arch/m6502/banking_stack_inputs.go` | Hunks (file added by another part) | 064a89d |
| `internal/arch/m6502/banking_value_source.go` | New file | 064a89d |
| `internal/arch/m6502/call_mapping.go` | New file | 064a89d |
| `internal/arch/m6502/explored_operand.go` | New file | 064a89d |
| `internal/arch/m6502/m6502.go` | Hunks | 064a89d |
| `internal/arch/m6502/parser.go` | Hunks | 064a89d |
| `internal/arch/m6502/split_caller_state.go` | Hunks | 064a89d |
| `internal/disasm/explored_operand.go` | New file | 064a89d |
| `internal/disasm/parser.go` | Hunks | 064a89d |
| `internal/disasm/parser_entries.go` | New file | 064a89d |
| `internal/disasm/speculative_operand.go` | Hunks | 52436fc |
| `internal/mapper/view_write.go` | New file | 064a89d |
| `internal/arch/m6502/banking_code_input_test.go`<br>`internal/arch/m6502/banking_data_input_test.go`<br>`internal/arch/m6502/banking_indexed_source_test.go`<br>`internal/arch/m6502/banking_partial_adc_test.go`<br>`internal/arch/m6502/banking_partial_add_test.go`<br>`internal/arch/m6502/banking_ram_fill_test.go`<br>`internal/arch/m6502/banking_ram_source_test.go`<br>`internal/arch/m6502/banking_ram_variants_test.go`<br>`internal/arch/m6502/banking_rom_input_test.go`<br>`internal/arch/m6502/banking_stack_range_test.go`<br>`internal/arch/m6502/banking_store_range_test.go`<br>`internal/arch/m6502/banking_uncertain_store_test.go`<br>`internal/arch/m6502/banking_zero_page_write_test.go`<br>`internal/disasm/explored_operand_test.go`<br>`internal/disasm/operand_call_test.go`<br>`internal/mapper/view_write_test.go` | New test files | 064a89d, 2f4316c, 36d9ea0, 4e87fa6, 52436fc, a68aa35, a8d8777 |
| `internal/arch/m6502/banking_carry_test.go`<br>`internal/arch/m6502/banking_cpu_test.go`<br>`internal/arch/m6502/banking_indexed_ram_test.go`<br>`internal/arch/m6502/banking_indirect_test.go`<br>`internal/arch/m6502/banking_loop_test.go`<br>`internal/arch/m6502/banking_ram_inherit_test.go`<br>`internal/arch/m6502/banking_ram_test.go`<br>`internal/disasm/banks_entries_test.go`<br>`internal/disasm/speculative_operand_test.go` | Test hunks for this part | 064a89d, 2f4316c, 4e87fa6, 52436fc |

Known boundaries protect operands before parsing. A call after a literal bank write waits. Code and data bank registers become function inputs. An unknown RAM read keeps its source. A function keeps up to two RAM value sets. Bounded indexed writes clear only the bytes that they can reach, and saved stack bytes survive them. INC, DEC, ADC, and SBC keep the known bits of a partly known value. The RAM-interrupt hunks of 064a89d belong to Part 35.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestFunctionCodeBanksKeepInstructionBoundaries|TestSharedFunctionKeepsCallerROMValues|TestDeferredIndexedRAMLoads|TestDeferredIndexedRAMRejectsChangedBytes|TestPartialADCAgreesWithConcreteInputs|TestPartialADCWithKnownOperands|TestPartialADCConstrainsMapperWrites|TestArithmeticMapperWriteRequestsCallerRAM|TestArithmeticReturnKeepsCarryInput|TestPartialAddMatchesAllConcreteInputs|TestPartialCounterKeepsMapperBits|TestFullRAMFillSelectsKnownBank|TestRAMFillWithUnknownIndexKeepsUnknownBytes|TestRAMCopyLoopRecordsInterruptTarget|TestRAMCopyLoopRejectsMapperRegisterInRAM|TestRAMValueSourceBounds|TestRAMValueSourceCopiesAndWrites|TestReturnedRAMValueSources|TestIndirectAddressesRequestCopiedRAMSources|TestExploreRAMCallbackSources|TestExploreRAMSourcesForLocalRTSTarget|TestUnknownRAMInputKeepsKnownVariantBudget|TestExploreROMTableIndexInputs|TestExploreROMTableRAMIndex|TestROMIndexDependenciesDoNotEstablishEquality|TestPartialStoreKeepsLocalStack|TestPartialStorePreservesSavedBank|TestPartialStoreCanOverwriteLocalStack|TestPartialIndirectStoreKeepsOtherRAM|TestPartialAbsoluteStoreKeepsOtherRAM|TestPartialStoreKeepsRAMBankSelector|TestUncertainStoreKeepsCommonRAMBits|TestUncertainStoreKeepsCartridgeRAMBits|TestUncertainStoreKeepsBankSelector|TestZeroPageStoresMatchConcreteIndexes)$'
go test -count=1 ./internal/disasm -run '^(TestKnownExploredOperandsKeepEvidenceStrength|TestRAMBankCallWaitsForUnparsedOperandOwner|TestViewInitializationKeepsDeferredCallsAfterPrimaryEntries)$'
go test -count=1 ./internal/mapper -run '^(TestViewWritesSelectOtherBanks)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 35: RAM interrupt handlers

Stage: S15. Requires parts: 12, 16, 32, 33, 34. Source commits: c232b72, 321fb0a, f6c33eb, b3f6753, 5867f89, 709bd06.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | c232b72, 321fb0a, f6c33eb, b3f6753, 5867f89 |
| `internal/arch/m6502/banking.go` | Hunks | c232b72, f6c33eb, b3f6753, 5867f89, 709bd06 |
| `internal/arch/m6502/banking_interrupt_pointer.go` | New file | b3f6753 |
| `internal/arch/m6502/banking_loop.go` | Hunks | 321fb0a |
| `internal/arch/m6502/banking_ram_interrupt.go` | New file | c232b72, b3f6753, 5867f89, 709bd06 |
| `internal/arch/m6502/banking_ram_prefix.go` | New file | 709bd06 |
| `internal/arch/m6502/banking_word_helper.go` | Hunks (file added by another part) | 5867f89 |
| `internal/arch/m6502/callback.go` | Hunks | b3f6753, 709bd06 |
| `internal/arch/m6502/callback_interrupt.go` | New file | b3f6753, 5867f89, 709bd06 |
| `internal/arch/m6502/callback_parallel.go` | New file | 709bd06 |
| `internal/arch/m6502/m6502.go` | Hunks | 5867f89, 709bd06 |
| `internal/disasm/banks.go` | Hunks | b3f6753, 5867f89, 709bd06 |
| `internal/disasm/banks_entries.go` | Hunks | b3f6753, 709bd06 |
| `internal/disasm/parser.go` | Hunks | 5867f89, 709bd06 |
| `internal/mapper/trace.go` | Hunks | 5867f89, 709bd06 |
| `internal/mapper/view.go` | Hunks | b3f6753, 709bd06 |
| `internal/arch/m6502/banking_interrupt_hint_test.go`<br>`internal/arch/m6502/banking_interrupt_limit_test.go`<br>`internal/arch/m6502/banking_interrupt_pointer_test.go`<br>`internal/arch/m6502/banking_ram_interrupt_copy_test.go`<br>`internal/arch/m6502/banking_ram_interrupt_loop_test.go`<br>`internal/arch/m6502/banking_ram_interrupt_source_test.go`<br>`internal/arch/m6502/banking_ram_interrupt_state_test.go`<br>`internal/arch/m6502/banking_ram_interrupt_test.go`<br>`internal/arch/m6502/banking_ram_prefix_test.go`<br>`internal/arch/m6502/banking_word_counter_test.go`<br>`internal/disasm/interrupt_callback_test.go`<br>`internal/disasm/ram_interrupt_test.go` | New test files | 321fb0a, 5867f89, 709bd06, b3f6753, c232b72, f6c33eb |
| `internal/arch/m6502/banking_word_helper_test.go`<br>`internal/arch/m6502/callback_test.go` | Test hunks for this part | 5867f89 |

An IRQ or NMI vector into a RAM `JMP` that code writes on a known path gives a speculative handler entry. Copy loops also record such trampolines. A full state budget still records handler entries. A handler that selects a bank and jumps through a RAM pointer is explored for each recorded pointer. The analysis follows RAM handler prologues and parallel callback assignments.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestInferredRAMInterruptHintKeepsItsPointerUse|TestLimitedExplorationKeepsInterruptHandlerEntries|TestInterruptUsesObservedRAMPointer|TestInterruptPointerKeepsObservedTargetsSeparate|TestInterruptPointerRejectsUncertainPrefixes|TestInterruptPointerFollowsChangedCodeBank|TestInterruptPointerRequestsSetterInputs|TestInterruptPointerRequiresBothBytes|TestRAMInterruptTrampolineUsesIndirectPointer|TestInterruptPointerWrittenBeforeTrampoline|TestRAMInterruptRequestsCopiedRAMBytes|TestRAMInterruptTargetCopiedByLoop|TestRAMInterruptRequestsStoredRAMSources|TestRAMInterruptDiscoveredByAnotherHandler|TestRAMInterruptTrampolineUsesCommonMapperState|TestRAMInterruptRequiresKnownWriter|TestExploreRAMInterruptTrampoline|TestRAMInterruptHelperRequestsItsInputs|TestRAMInterruptDoesNotCopyMainRegisters|TestRAMInterruptRequiresCompleteJump|TestRAMInterruptRunsPrefixBeforeJump|TestRAMInterruptPrefixWithoutTarget|TestRAMInterruptHintReplaysPrefix|TestRAMInterruptRejectsUnsafePrefixes|TestWordCounterHelperKeepsCallerPointer)$'
go test -count=1 ./internal/disasm -run '^(TestConfirmedRAMInterruptUsesParsedAssignment|TestViewDiscoveryTracksRAMInterruptEvidence|TestRAMInterruptPrefixUsesFinalJumpOperands|TestParallelRAMInterruptAssignments|TestRAMInterruptTrampolinePreservesKnownOperands)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 36: Module vectors and copied return code

Stage: S16. Requires parts: 16, 34. Source commits: dc51353, 4cf735b, a1fa012.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks | dc51353, 4cf735b |
| `internal/arch/m6502/banking_callers.go` | Hunks | 4cf735b |
| `internal/arch/m6502/banking_jump_vectors.go` | New file | dc51353, 4cf735b |
| `internal/arch/m6502/banking_mirrored_return.go` | New file | dc51353 |
| `internal/arch/m6502/banking_widen.go` | New file | 4cf735b |
| `internal/arch/m6502/m6502.go` | Hunks | 4cf735b, a1fa012 |
| `internal/arch/m6502/module_vectors.go` | New file | 4cf735b, a1fa012 |
| `internal/disasm/parser.go` | Hunks | a1fa012 |
| `internal/arch/m6502/banking_jump_vectors_test.go`<br>`internal/arch/m6502/banking_mirrored_return_test.go`<br>`internal/arch/m6502/banking_module_bank_test.go`<br>`internal/arch/m6502/banking_widen_test.go`<br>`internal/arch/m6502/module_vectors_test.go`<br>`internal/pipeline/module_vectors_test.go` | New test files | 4cf735b, a1fa012, dc51353 |
| `internal/arch/m6502/banking_inherit_test.go` | Test hunks for this part | 4cf735b |

Follow JMP stubs after a dispatcher. Queue module JMP tables with two or more stubs as entries. Parse module exports after jump tables, and keep data exports. A return tail that code copies to RAM stays in the old bank. Root widening uses the physical bank as its key.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestAdjacentJumpVectorsKeepPointerBits|TestAdjacentJumpVectorsRequireRepeatedStubs|TestAdjacentJumpVectorsRejectDifferentPointerBits|TestGuessedCodeDoesNotInferAdjacentJumpVectors|TestBankSwitchKeepsMirroredReturnCode|TestMirroredReturnRequiresCompleteMatchingTail|TestModuleBankRequiresTheSameSelector|TestJumpVectorsDoNotInferAnIndependentBankTarget|TestMappedRootsKeepPhysicalBanks|TestMappedWindowRootsKeepPhysicalBanks|TestUnmappedRootCanGuessBanks|TestSpeculativeRootsKeepTheMergeLimit|TestStaticRootsCanMergeOtherWindows|TestRootWideningKeepsUnmappedCodeSeparate|TestRootWideningKeepsFunctionMerges|TestModuleVectorsRespectDataHints|TestModuleVectorsExcludeInterruptVectorBytes)$'
go test -count=1 ./internal/pipeline -run '^(TestKnownModulePointerKeepsOtherVectorCode|TestModuleVectorsUseWritableRAMPointers|TestModuleVectorsKeepRecognizedDataExports|TestModuleVectorKeepsFunctionWithUnofficialBody|TestModuleVectorKeepsFunctionAfterUnusedSlot|TestModuleVectorsRequireRepeatedStubsAndRAMPointer|TestModuleVectorsRequireTheSameBankSelector|TestGuessedModuleDispatcherDoesNotDeclareOtherEntries)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 37: Inline-call continuation

Stage: S17. Requires parts: 14, 30, 32, 34. Source commits: cc3f1dd, 61f6214.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks | cc3f1dd |
| `internal/arch/m6502/banking_ram_inputs.go` | Hunks | cc3f1dd |
| `internal/arch/m6502/banking_stack.go` | Hunks | cc3f1dd |
| `internal/arch/m6502/inline_call.go` | Hunks | 61f6214 |
| `internal/arch/m6502/m6502.go` | Hunks | 61f6214 |
| `internal/arch/m6502/parser.go` | Hunks | 61f6214 |
| `internal/disasm/banks.go` | Hunks | cc3f1dd |
| `internal/disasm/banks_entries.go` | Hunks | cc3f1dd |
| `internal/disasm/banks_inline.go` | New file | cc3f1dd |
| `internal/disasm/explored_operand.go` | Hunks (file added by another part) | 61f6214 |
| `internal/disasm/parser.go` | Hunks | 61f6214 |
| `internal/disasm/parser_entries.go` | Hunks (file added by another part) | 61f6214 |
| `internal/mapper/trace.go` | Hunks | cc3f1dd |
| `internal/arch/m6502/banking_word_precision_test.go`<br>`internal/arch/m6502/banking_word_speculation_test.go`<br>`internal/disasm/banks_inline_test.go`<br>`internal/disasm/inline_continuation_test.go` | New test files | 61f6214, cc3f1dd |
| `internal/arch/m6502/banking_ram_inputs_test.go`<br>`internal/arch/m6502/inline_call_test.go` | Test hunks for this part | 61f6214, cc3f1dd |

The static parser skips the inline operand bytes of a recognized helper and continues after them. Inline-call boundaries (`Stop.Inline`) stay across rounds.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestWordHelperKeepsMultipleCallerPointers|TestInlineReaderKeepsMultipleArithmeticReturns|TestGuessedWordHelperKeepsBoundedPointerTargets)$'
go test -count=1 ./internal/disasm -run '^(TestMappingRoundKeepsInlineCallBoundary|TestRetainedInlineBoundaryUsesPhysicalBank|TestRetainedInlineBoundaryKeepsKnownContinuation|TestInlineReaderResumesAfterAdjustedReturn|TestUnknownCallHelperKeepsOrdinaryContinuation)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 38: Mapper 111: GTROM

Stage: S4 (mapper files), S16 (m6502 files). Requires parts: 1, 2, 14, 19, 24, 36. Source commits: 594aae0.

| File | Change | Source commits |
|------|--------|----------------|
| `docs/mappers.md` | Hunks | 594aae0 |
| `internal/arch/m6502/banking.go` | Hunks | 594aae0 |
| `internal/arch/m6502/banking_control_access.go` | New file | 594aae0 |
| `internal/arch/m6502/banking_mirrored_return.go` | Hunks (file added by another part) | 594aae0 |
| `internal/arch/m6502/banking_operand.go` | New file | 594aae0 |
| `internal/arch/m6502/banking_probe.go` | Hunks | 594aae0 |
| `internal/arch/m6502/module_vectors.go` | Hunks (file added by another part) | 594aae0 |
| `internal/mapper/control_read.go` | New file | 594aae0 |
| `internal/mapper/expansion.go` | New file | 594aae0 |
| `internal/mapper/gtrom.go` | New file | 594aae0 |
| `internal/mapper/model.go` | Hunks | 594aae0 |
| `internal/mapper/nina003.go` | Hunks (file added by another part) | 594aae0 |
| `internal/quality/quality.go` | Hunks | 594aae0 |
| `internal/arch/m6502/banking_control_access_test.go`<br>`internal/emulation/gtrom_test.go`<br>`internal/mapper/gtrom_test.go`<br>`internal/pipeline/gtrom_test.go`<br>`internal/quality/expansion_test.go` | New test files | 594aae0 |
| `internal/arch/m6502/banking_pointer_probe_test.go` | Test hunks for this part | 594aae0 |

Add the GTROM PRG model (mapper 111). A read of the control port makes the bank unknown. Control-port operands count as plausible code. The quality report accepts the `$4020-$5FFF` ports of mappers 79 and 111. Stage S4 takes the `internal/mapper` files. A probe showed that GTROM ROMs disassemble and reassemble on the `main` engine without `ReadBankLatch`. Stage S16 takes the `internal/arch/m6502` files.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestGTROMControlReadsChangeTheNextMapping|TestGTROMWritesAccountForDummyReads)$'
go test -count=1 ./internal/emulation -run '^(TestRunRecordsGTROMBankChanges)$'
go test -count=1 ./internal/mapper -run '^(TestGTROMRegisterDecoding|TestGTROMBankBits|TestGTROMRejectsUnsupportedLayout|TestGTROMLatchReads)$'
go test -count=1 ./internal/pipeline -run '^(TestGTROMBankSwitchOutput)$'
go test -count=1 ./internal/quality -run '^(TestExpansionRegisterWarnings)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 39: Mapper 232: Quattro

Stage: S4 (mapper files), S16 (m6502 files). Requires parts: 4, 8, 36, 38. Source commits: ed87e02.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking_widen.go` | Hunks (file added by another part) | ed87e02 |
| `internal/mapper/model.go` | Hunks | ed87e02 |
| `internal/mapper/quattro.go` | New file | ed87e02 |
| `internal/mapper/quattro_test.go`<br>`internal/pipeline/quattro_test.go` | New test files | ed87e02 |
| `internal/arch/m6502/banking_widen_test.go` | Test hunks for this part | ed87e02 |

Add the Quattro PRG model (mapper 232) with the block and page registers and the Aladdin submapper. Root keys cover all banks. The pinned emulator has no catalog entry for mapper 232, so it gives no hints. Stage S4 takes `internal/mapper/quattro.go`. Stage S16 takes the `banking_widen.go` hunks.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/mapper -run '^(TestQuattroBlockAndPageRegisters|TestQuattroUnknownAndPartialRegisters|TestQuattroRegisterDependencies|TestQuattroAladdinOuterBits|TestQuattroMirrorsSmallerROMs|TestQuattroRejectsUnsupportedBoards)$'
go test -count=1 ./internal/pipeline -run '^(TestQuattroBlockSwitchOutput)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 40: Code copied to RAM

Stage: S18. Requires parts: 35. Source commits: f5917e7, 164c707.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks | f5917e7, 164c707 |
| `internal/arch/m6502/banking_ram_code.go` | New file | 164c707 |
| `internal/arch/m6502/banking_ram_control.go` | New file | 164c707 |
| `internal/arch/m6502/banking_ram_flow.go` | New file | 164c707 |
| `internal/arch/m6502/banking_ram_prefix.go` | Hunks (file added by another part) | f5917e7 |
| `internal/arch/m6502/banking_ram_retire.go` | Hunks | 164c707 |
| `internal/arch/m6502/banking_ram_transfer.go` | New file | f5917e7, 164c707 |
| `internal/arch/m6502/banking_ram_control_test.go`<br>`internal/arch/m6502/banking_ram_transfer_test.go`<br>`internal/pipeline/ram_control_test.go`<br>`internal/pipeline/ram_transfer_test.go` | New test files | 164c707, f5917e7 |

Follow a bank trampoline that code copies to RAM. Code in RAM follows branches and PRG calls, and it resumes at the RAM return address.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestRAMProgramBranchesAndROMCalls|TestRAMProgramFollowsUnknownBranch|TestRAMProgramStopsWhenHelperChangesCode|TestRAMProgramJoinsLoopValues|TestRAMProgramKeepsConsecutiveBranchFlags|TestRAMProgramControlReadForgetsBank|TestRAMJumpFollowsCopiedBankSwitch|TestRAMJumpKeepsCallerRegisterValues|TestRAMJumpRequestsCallerCodeAndRegisters|TestRAMJumpRejectsIncompleteOrChangedCode|TestRAMJumpFollowsBranchAndCall)$'
go test -count=1 ./internal/pipeline -run '^(TestRAMLoaderResumesAfterROMHelper|TestCopiedRAMBankTrampolineOutput)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 41: Bank output origin by instruction quality

Stage: S6. Requires parts: 1, 9, 26. Source commits: 8233918.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/disasm/merge.go` | Hunks | 8233918 |
| `internal/disasm/merge_quality.go` | New file | 8233918 |
| `internal/quality/bank_preservation.go` | New file | 8233918 |
| `internal/quality/bank_score.go` | New file | 8233918 |
| `internal/quality/compare.go` | Hunks | 8233918 |
| `internal/quality/executed_views.go` | Hunks (file added by another part) | 8233918 |
| `internal/quality/unmatched_views.go` | New file | 8233918 |
| `internal/disasm/merge_quality_test.go`<br>`internal/quality/bank_preservation_test.go`<br>`internal/quality/bank_score_test.go`<br>`internal/quality/unmatched_views_test.go` | New test files | 8233918 |

The merge can choose a cleaner output origin for a bank by its quality score. The quality report lists decoded origins that no sample matches. Stage S6 adds `internal/quality/bank_score.go`, `internal/quality/bank_preservation.go`, and their tests. Add on target: `AnalyzeBank` shifts `Report.Warnings`, but `main` has no such field before S12. Leave out that loop in S6, and add it in S12. The hunks of `compare.go` and `executed_views.go`, and `unmatched_views.go` with its tests, belong to S12, because they are coverage code. If `merge_quality.go` needs the `internal/disasm` hunks of 3a84c43, move this part to S12.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/disasm -run '^(TestMergerUsesQualityWithoutLosingDecodedInstructions)$'
go test -count=1 ./internal/quality -run '^(TestPreservesDecodedBankAcrossCPUOrigins|TestPreservesDecodedBankRejectsChangedOutput|TestPreservesDecodedBankDoesNotRequireRawStarts|TestCleanInstructionScoreUsesEvidenceSize|TestCleanInstructionScoreBounds|TestAnalyzeBankPreservesOffsetsAndInput|TestAnalyzeBankUsesMapperRegisters)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

#### Part 42: Checkpoint 59827e1

Stage: S19 (hold). Requires parts: 34, 35, 36, 37. Source commits: 59827e1.

| File | Change | Source commits |
|------|--------|----------------|
| `internal/arch/m6502/banking.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_branch_paths.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_carry.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_cpu.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_cpu_equal.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_dispatch_entries.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_inline_probe.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_input_variants.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_loop.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_partial_adc.go` | Hunks (file added by another part) | 59827e1 |
| `internal/arch/m6502/banking_precise_loop.go` | Hunks (file added by another part) | 59827e1 |
| `internal/arch/m6502/banking_probe.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_probe_alignment.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_ram_inputs.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_ram_retire.go` | Hunks | 59827e1 |
| `internal/arch/m6502/banking_ram_write_input.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_rom_input.go` | Hunks (file added by another part) | 59827e1 |
| `internal/arch/m6502/banking_scalar_ram.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_split_interleaved.go` | Hunks (file added by another part) | 59827e1 |
| `internal/arch/m6502/banking_stack_probe.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_unary_bit.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_unary_input.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_untaken_branch.go` | New file | 59827e1 |
| `internal/arch/m6502/banking_value_source.go` | Hunks (file added by another part) | 59827e1 |
| `internal/arch/m6502/call_bank_effect.go` | New file | 59827e1 |
| `internal/arch/m6502/callback.go` | Hunks | 59827e1 |
| `internal/arch/m6502/inferred_inline.go` | New file | 59827e1 |
| `internal/arch/m6502/inferred_transfer.go` | New file | 59827e1 |
| `internal/arch/m6502/parser.go` | Hunks | 59827e1 |
| `internal/disasm/alias_entries.go` | New file | 59827e1 |
| `internal/disasm/banks.go` | Hunks | 59827e1 |
| `internal/disasm/disasm.go` | Hunks | 59827e1 |
| `internal/disasm/parser.go` | Hunks | 59827e1 |
| `internal/disasm/parser_entries.go` | Hunks (file added by another part) | 59827e1 |
| `internal/mapper/view.go` | Hunks | 59827e1 |
| `internal/mapper/view_write.go` | Hunks (file added by another part) | 59827e1 |
| `internal/arch/m6502/banking_code_publication_test.go`<br>`internal/arch/m6502/banking_counter_input_test.go`<br>`internal/arch/m6502/banking_dispatch_entries_test.go`<br>`internal/arch/m6502/banking_input_join_test.go`<br>`internal/arch/m6502/banking_probe_alignment_test.go`<br>`internal/arch/m6502/banking_ram_bank_test.go`<br>`internal/arch/m6502/banking_ram_copy_test.go`<br>`internal/arch/m6502/banking_ram_join_input_test.go`<br>`internal/arch/m6502/banking_ram_write_input_test.go`<br>`internal/arch/m6502/banking_return_confidence_test.go`<br>`internal/arch/m6502/banking_scalar_ram_test.go`<br>`internal/arch/m6502/banking_shift_dependency_test.go`<br>`internal/arch/m6502/banking_shift_input_test.go`<br>`internal/arch/m6502/banking_stack_probe_test.go`<br>`internal/arch/m6502/banking_target_prefix_test.go`<br>`internal/arch/m6502/banking_unary_call_test.go`<br>`internal/arch/m6502/banking_unary_input_test.go`<br>`internal/arch/m6502/banking_untaken_branch_test.go`<br>`internal/arch/m6502/banking_write_origin_test.go`<br>`internal/arch/m6502/inferred_transfer_test.go`<br>`internal/arch/m6502/plausible_reader_test.go`<br>`internal/disasm/alias_entry_test.go`<br>`internal/disasm/bank_helper_call_test.go`<br>`internal/disasm/entry_flow_test.go`<br>`internal/disasm/entry_operand_test.go`<br>`internal/disasm/inferred_bank_test.go`<br>`internal/disasm/inferred_inline_test.go`<br>`internal/disasm/known_dispatch_entries_test.go`<br>`internal/disasm/mapping_continuation_test.go`<br>`internal/disasm/module_priority_test.go`<br>`internal/mapper/view_entry_test.go`<br>`internal/mapper/view_write_may_test.go`<br>`internal/pipeline/alias_test.go` | New test files | 59827e1 |
| `internal/arch/m6502/banking_counter_loop_test.go`<br>`internal/arch/m6502/banking_input_variants_test.go`<br>`internal/arch/m6502/banking_loop_test.go`<br>`internal/arch/m6502/banking_obsolete_test.go`<br>`internal/arch/m6502/banking_partial_adc_test.go`<br>`internal/arch/m6502/banking_provenance_test.go`<br>`internal/arch/m6502/banking_ram_inputs_test.go`<br>`internal/arch/m6502/banking_ram_source_test.go`<br>`internal/arch/m6502/banking_ram_variants_test.go`<br>`internal/arch/m6502/banking_return_test.go`<br>`internal/arch/m6502/banking_rom_input_test.go`<br>`internal/disasm/banks_entries_test.go`<br>`internal/disasm/disasm_test.go`<br>`internal/disasm/operand_call_test.go` | Test hunks for this part | 59827e1 |

This commit is a checkpoint of unfinished work. It adds scalar RAM and unary inputs, common-bit variant joins, entry-only markers, deferred uncertain bank calls, and alias fill. It also makes code that starts with JSR or JMP into unreadable I/O become data. `docs/bank-quality-resume.md` lists known ROM quality regressions at this commit. Do not merge it as one part. See deferred proposal 8.3.

**Focused check.**

```sh
go build ./...
go test -count=1 ./internal/arch/m6502 -run '^(TestExplorationDoesNotPublishStoppedUnofficialCode|TestSpeculativeSequentialUnofficialCodeIsAllowed|TestCounterStepRequestsIndexInput|TestKnownDispatchDoesNotExecuteOtherEntries|TestCPUInputFallbackKeepsCommonBits|TestPlausibleCodeRequiresConsistentAlignment|TestPlausibleCodeKeepsRecordedOverlappingCode|TestRAMInputsStayInTheirFunctionBank|TestRAMInputsKeepUnknownEntryBank|TestDeferredRAMCopy|TestRAMInputFallbackKeepsCommonBits|TestIndexedRAMStoreKeepsCallerPointer|TestRAMWriteIndexSourceUsesWritableRange|TestSpeculativeReturnKeepsTheCallerContinuation|TestSpeculativeSameBankReturnRequiresCodeEvidence|TestScalarRAMInputs|TestShiftMapperWriteRequestsCallerRAM|TestExploreShiftedROMIndexInput|TestShiftInputOnlyMarksUnknownResults|TestGuessedCodeRejectsUnreturnedStatusByte|TestCodePrefixStackKeepsMirroredFrameWrites|TestGuessedTransferChecksTargetPrefix|TestTransferPrefixKeepsCallDataAndControlReads|TestComputedMapperResultDoesNotRequireCalleeInputs|TestComputedComparisonRequestsInputsForReturnedFlags|TestComputedScalarReturnResolvesCaller|TestComputedCounterReturnResolvesCallerRAM|TestComputedInputKeepsOpaqueReads|TestComputedInputsComposeAcrossFrames|TestComputedMixedOperationsKeepDependency|TestComputedInputKeepsPartialCallerBits|TestComputedInputSimplifiesIdentityAndZero|TestComputedShiftReturnKeepsCarry|TestComputedBitExtractionResolvesCaller|TestUntakenBranchKeepsStaticCodeWithoutExecutingIt|TestUntakenBranchRequiresPlausibleForwardTarget|TestBankWriteKeepsGuessedCodeSpeculative|TestGuessedBankWriteRequiresPlausibleContinuation|TestInferredTransferRequiresExecutableMemory|TestCodeProbeStopsAtReturnAddressReader|TestCodeProbeRejectsUnprovenInlineReaders|TestGuessedReturnKeepsInlineReaderContinuation|TestInlineReaderChecksTheReturnPointer|TestPlausibleReaderAfterCallUsesFixedBank)$'
go test -count=1 ./internal/disasm -run '^(TestSelectedOriginKeepsCalledCodeFromAnotherView|TestAliasEntriesKeepExistingRecords|TestBankHelperCallWaitsForTheOperandOwner|TestUnexploredCallRejectsIOInstructionTarget|TestRelativeBranchKeepsDistanceToRejectedEntry|TestMarkedEntryDoesNotProveJumpWasExplored|TestAnalyzedJumpKeepsItsMappingFlow|TestMarkedJumpKeepsPrimaryInstructionOperands|TestEntryMarkerCannotOverrideAnalyzedOperand|TestBankHelperCannotProveUnofficialCallInOldBank|TestInlineReaderKeepsDeferredReturnData|TestKnownRAMDispatchKeepsOtherCodeEntries|TestGuessedCallDefersStoppedContinuation|TestModuleExportsPrecedeSpeculativeOperandSeeds)$'
go test -count=1 ./internal/mapper -run '^(TestViewEntryBoundaryWaitsForInstructionAnalysis|TestPartialWriteMaySelectAnotherBank)$'
go test -count=1 ./internal/pipeline -run '^(TestBankAliasKeepsCalledFunctionAtOutputOrigin)$'
```

**Exit condition.** The module builds. The focused tests pass. The stage measurement shows no unaccepted regression.

## 7. Mixed-file ownership

A file in this table has hunks in more than one part. "Interleaved" means that the commit history alternates between parts. The value comes from the review of 2026-10-24. A dash means that the file was not checked. A file that more than one stage changes needs the most care. Build its text one stage at a time, and use the commit order only as a guide.

| Path | Parts | Stages | Interleaved | Note |
|------|-------|--------|-------------|------|
| `docs/mappers.md` | 5, 6, 11, 12, 13, 14, 15, 16, 18, 21, 22, 23, 24, 27, 29, 30, 32, 33, 34, 35, 38 | S3, S4, S8, S9, S10, S11, S12, S13, S14, S15, S16, S20 | yes | Each part adds the paragraphs for its behavior. The paragraph order in the final file is the guide. |
| `docs/options.md` | 19, 20, 21, 26, 27 | S2, S12, S20 | no | Part 19 takes the `-emulate` paragraph. Part 20 takes the quality paragraphs. |
| `go.mod` | 2, 27 | S2, S12 | - |  |
| `go.sum` | 2, 27 | S2, S12 | - |  |
| `internal/arch/m6502/banking.go` | 8, 9, 10, 11, 12, 14, 15, 19, 30, 32, 33, 34, 35, 36, 37, 38, 40, 42 | S3, S4, S5, S6, S7, S8, S9, S10, S11, S12, S13, S14, S15, S16, S17, S18, S19 | yes | The core of the flow model. 29 commits change it. Part 8 takes the view result and stops. Parts 9 to 12, 14, and 15 add their own functions and call sites. |
| `internal/arch/m6502/banking_branch_paths.go` | 12, 32, 42 | S9, S13, S19 | - |  |
| `internal/arch/m6502/banking_callers.go` | 12, 36 | S9, S16 | - |  |
| `internal/arch/m6502/banking_carry.go` | 11, 34, 42 | S8, S14, S19 | - |  |
| `internal/arch/m6502/banking_carry_test.go` | 11, 12, 34 | S8, S9, S14 | no |  |
| `internal/arch/m6502/banking_counter_loop_test.go` | 32, 42 | S13, S19 | - |  |
| `internal/arch/m6502/banking_cpu.go` | 8, 11, 12, 16, 32, 34, 42 | S5, S8, S9, S10, S13, S14, S19 | yes | The abstract CPU state. Parts 8, 11, 12, and 16 add fields and operations. |
| `internal/arch/m6502/banking_cpu_equal.go` | 12, 34, 42 | S9, S14, S19 | - |  |
| `internal/arch/m6502/banking_cpu_test.go` | 8, 11, 12, 34 | S5, S8, S9, S14 | no |  |
| `internal/arch/m6502/banking_indexed_mapper.go` | 12, 34 | S9, S14 | - |  |
| `internal/arch/m6502/banking_indexed_ram_test.go` | 12, 34 | S9, S14 | - |  |
| `internal/arch/m6502/banking_indirect_test.go` | 12, 34 | S9, S14 | - |  |
| `internal/arch/m6502/banking_inherit_test.go` | 11, 12, 36 | S8, S9, S16 | no |  |
| `internal/arch/m6502/banking_input_variants.go` | 12, 42 | S9, S19 | - |  |
| `internal/arch/m6502/banking_input_variants_test.go` | 12, 42 | S9, S19 | - |  |
| `internal/arch/m6502/banking_loop.go` | 12, 34, 35, 42 | S9, S14, S15, S19 | - |  |
| `internal/arch/m6502/banking_loop_test.go` | 12, 34, 42 | S9, S14, S19 | - |  |
| `internal/arch/m6502/banking_memory.go` | 12, 34 | S9, S14 | - |  |
| `internal/arch/m6502/banking_mirrored_return.go` | 36, 38 | S4, S16 | - |  |
| `internal/arch/m6502/banking_obsolete_test.go` | 10, 12, 42 | S7, S9, S19 | no |  |
| `internal/arch/m6502/banking_partial_adc.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_partial_adc_test.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_pointer_probe_test.go` | 11, 38 | S4, S8, S16 | - |  |
| `internal/arch/m6502/banking_precise_loop.go` | 32, 34, 42 | S13, S14, S19 | - |  |
| `internal/arch/m6502/banking_probe.go` | 14, 38, 42 | S3, S4, S10, S16, S19 | - |  |
| `internal/arch/m6502/banking_provenance_test.go` | 12, 42 | S9, S19 | - |  |
| `internal/arch/m6502/banking_ram.go` | 11, 12, 34 | S8, S9, S14 | no |  |
| `internal/arch/m6502/banking_ram_inherit_test.go` | 12, 34 | S9, S14 | - |  |
| `internal/arch/m6502/banking_ram_inputs.go` | 12, 32, 34, 37, 42 | S9, S13, S14, S17, S19 | - |  |
| `internal/arch/m6502/banking_ram_inputs_test.go` | 12, 32, 37, 42 | S9, S13, S17, S19 | - |  |
| `internal/arch/m6502/banking_ram_prefix.go` | 35, 40 | S15, S18 | - |  |
| `internal/arch/m6502/banking_ram_retire.go` | 12, 40, 42 | S9, S18, S19 | - |  |
| `internal/arch/m6502/banking_ram_source_test.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_ram_test.go` | 11, 12, 34 | S8, S9, S14 | no |  |
| `internal/arch/m6502/banking_ram_values.go` | 12, 31 | S9 | - |  |
| `internal/arch/m6502/banking_ram_variants_test.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_return_test.go` | 10, 30, 42 | S7, S9, S19 | - |  |
| `internal/arch/m6502/banking_rom_input.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_rom_input_test.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_split_interleaved.go` | 33, 42 | S11, S19 | - |  |
| `internal/arch/m6502/banking_split_table.go` | 16, 33, 34 | S10, S11, S14 | - |  |
| `internal/arch/m6502/banking_stack.go` | 11, 12, 15, 32, 34, 37 | S3, S8, S9, S10, S13, S14, S17 | yes | Part 11 adds local stack saves. Part 12 adds RAM interplay. Part 15 adds stack-built RTS targets. |
| `internal/arch/m6502/banking_stack_inputs.go` | 32, 34 | S13, S14 | - |  |
| `internal/arch/m6502/banking_stack_test.go` | 11, 15 | S3, S8, S10 | yes |  |
| `internal/arch/m6502/banking_test.go` | 8, 9, 10 | S5, S6, S7 | no |  |
| `internal/arch/m6502/banking_value_source.go` | 34, 42 | S14, S19 | - |  |
| `internal/arch/m6502/banking_widen.go` | 36, 39 | S4, S16 | - |  |
| `internal/arch/m6502/banking_widen_test.go` | 36, 39 | S4, S16 | - |  |
| `internal/arch/m6502/banking_word_helper.go` | 32, 35 | S13, S15 | - |  |
| `internal/arch/m6502/banking_word_helper_test.go` | 32, 35 | S13, S15 | - |  |
| `internal/arch/m6502/callback.go` | 16, 29, 33, 35, 42 | S10, S11, S15, S19 | - |  |
| `internal/arch/m6502/callback_test.go` | 16, 35 | S10, S15 | - |  |
| `internal/arch/m6502/inline_call.go` | 14, 37 | S3, S10, S17 | - |  |
| `internal/arch/m6502/inline_call_test.go` | 14, 37 | S3, S10, S17 | - |  |
| `internal/arch/m6502/jumpengine.go` | 13, 14, 15, 16, 17 | S3, S10 | yes | Parts 13 to 17 each add one detection path. |
| `internal/arch/m6502/jumpengine_context_test.go` | 17, 33 | S10, S11 | - |  |
| `internal/arch/m6502/m6502.go` | 3, 8, 10, 15, 16, 18, 34, 35, 36, 37 | S1, S3, S5, S7, S10, S12, S14, S15, S16, S17 | yes | Part 3 takes the KIL condition. Part 8 takes the view analysis. Parts 10, 15, 16, and 18 take their fields and interface methods. |
| `internal/arch/m6502/module_vectors.go` | 36, 38 | S4, S16 | - |  |
| `internal/arch/m6502/parser.go` | 8, 10, 12, 18, 34, 37, 42 | S5, S7, S9, S12, S14, S17, S19 | yes | Part 8 takes the view analysis start. Parts 10, 12, and 18 take the code evidence checks. |
| `internal/arch/m6502/plausible_test.go` | 10, 11 | S7, S8 | no |  |
| `internal/arch/m6502/returns_test.go` | 10, 11 | S7, S8 | no |  |
| `internal/arch/m6502/split_caller_state.go` | 16, 34 | S10, S14 | - |  |
| `internal/arch/m6502/split_table.go` | 13, 16, 17, 33 | S3, S10, S11 | no | Part 13 adds the file. Parts 16 and 17 extend it. |
| `internal/disasm/banks.go` | 8, 9, 10, 12, 18, 19, 26, 28, 30, 35, 37, 42 | S5, S6, S7, S9, S12, S15, S17, S19 | yes | Part 8 takes the per-view analysis. Part 9 takes the origin choice. Part 19 takes the emulation hints (not listed in the Parts column). |
| `internal/disasm/banks_entries.go` | 12, 30, 33, 35, 37 | S9, S11, S15, S17 | - |  |
| `internal/disasm/banks_entries_test.go` | 12, 30, 33, 34, 42 | S9, S11, S14, S19 | - |  |
| `internal/disasm/banks_provenance_test.go` | 12, 18 | S9, S12 | yes |  |
| `internal/disasm/banks_test.go` | 8, 10, 16, 18 | S5, S7, S10, S12 | yes |  |
| `internal/disasm/branch_reference_test.go` | 10, 28 | S5, S7 | - |  |
| `internal/disasm/code.go` | 10, 28 | S5, S7 | - |  |
| `internal/disasm/disasm.go` | 8, 10, 12, 16, 18, 42 | S5, S7, S9, S10, S12, S19 | yes | Part 8 takes the fields. Later parts add small hooks. |
| `internal/disasm/disasm_test.go` | 8, 14, 42 | S3, S5, S10, S19 | no |  |
| `internal/disasm/entries_test.go` | 9, 12 | S6, S9 | no |  |
| `internal/disasm/executed.go` | 18, 26 | S12 | - |  |
| `internal/disasm/executed_test.go` | 18, 26 | S12 | - |  |
| `internal/disasm/explored_operand.go` | 34, 37 | S14, S17 | - |  |
| `internal/disasm/jumpengine_test.go` | 14, 16, 17 | S3, S10 | no |  |
| `internal/disasm/merge.go` | 8, 9, 18, 41 | S5, S6, S12 | no | Part 8 takes the merge. Part 9 takes the origin merge. Part 18 takes the operand-label hunk. |
| `internal/disasm/merge_test.go` | 8, 9, 18, 28 | S5, S6, S7, S12 | no |  |
| `internal/disasm/operand_call_test.go` | 34, 42 | S14, S19 | - |  |
| `internal/disasm/parser.go` | 8, 10, 12, 16, 18, 29, 34, 35, 36, 37, 42 | S5, S7, S9, S10, S12, S14, S15, S16, S17, S19 | yes | Part 8 takes the view-aware parser. Parts 10, 12, 16, and 18 take their checks. |
| `internal/disasm/parser_entries.go` | 34, 37, 42 | S14, S17, S19 | - |  |
| `internal/disasm/speculative_flow_test.go` | 10, 12, 18 | S7, S9, S12 | no |  |
| `internal/disasm/speculative_operand.go` | 10, 34 | S7, S14 | - |  |
| `internal/disasm/speculative_operand_test.go` | 10, 34 | S7, S14 | - |  |
| `internal/disasm/split_table_test.go` | 13, 33 | S3, S11 | - |  |
| `internal/disasm/unexplored_call_test.go` | 10, 29 | S7, S10 | - |  |
| `internal/emulation/emulation.go` | 2, 26 | S12 | - |  |
| `internal/emulation/emulation_test.go` | 2, 26 | S12 | - |  |
| `internal/jumpengine/jumpengine.go` | 14, 26 | S3, S10, S12 | - |  |
| `internal/mapper/layout.go` | 4, 5, 7, 8, 10, 11 | S4, S5, S7, S8, S9 | yes | Part 4 takes the state model. Part 8 takes `selectMapping`. Part 10 takes the guess helpers. Part 11 takes carry-related reads. |
| `internal/mapper/mapper.go` | 4, 7 | S4, S9 | no |  |
| `internal/mapper/mmc1.go` | 4, 5, 7 | S4, S9 | yes |  |
| `internal/mapper/mmc3.go` | 4, 5, 7 | S4, S9 | yes |  |
| `internal/mapper/mapper_test.go` | 4 | S4 | - | A file of `main`. Commit `099b6a9` adds only `newTestMapper`. Later mapper tests of S4 to S16 also call it. |
| `internal/mapper/mmc_test.go` | 4, 8, 9 | S4, S5, S6 | no |  |
| `internal/mapper/model.go` | 4, 5, 6, 7, 22, 23, 24, 38, 39 | S4, S9, S16 | yes | Part 4 takes the interface. Part 5 takes the board layouts. Part 6 takes the MMC2 layout. Part 7 takes the RAM size. |
| `internal/mapper/nina003.go` | 24, 38 | S4, S16 | - |  |
| `internal/mapper/processor.go` | 4, 28 | S4, S5, S7 | - |  |
| `internal/mapper/simple.go` | 4, 5, 22, 25 | S4 | yes |  |
| `internal/mapper/trace.go` | 8, 10, 12, 19, 35, 37 | S5, S7, S9, S12, S15, S17 | no | Part 8 takes the view result types. Part 19 also takes the `Emulated` hint field. |
| `internal/mapper/view.go` | 8, 9, 10, 12, 19, 35, 42 | S5, S6, S7, S9, S12, S15, S19 | no | Part 8 adds the file. Parts 9, 10, and 12 add view fields and entry rules. |
| `internal/mapper/view_write.go` | 34, 42 | S14, S19 | - |  |
| `internal/options/options.go` | 19, 20 | S2, S12 | no |  |
| `internal/pipeline/camerica_test.go` | 23, 27 | S4, S12 | - |  |
| `internal/pipeline/quality.go` | 20, 26 | S12 | - |  |
| `internal/pipeline/quality_test.go` | 20, 26 | S2, S12 | - |  |
| `internal/quality/compare.go` | 1, 26, 41 | S12 | - |  |
| `internal/quality/executed_views.go` | 26, 41 | S12 | - |  |
| `internal/quality/quality.go` | 1, 38 | S2, S4, S16 | - |  |
| `internal/quality/sample.go` | 1, 26 | S12 | - |  |
| `internal/vars/vars.go` | 8, 10 | S5, S7 | no |  |
| `internal/vars/vars_test.go` | 8, 10 | S5, S7 | no |  |

Files that have no owner: none. A script checked that each of the 368 changed files of `main..099b6a9` has an owner part or is excluded, and that each path in the part tables exists in `099b6a9`.

## 8. Deferred proposals

### 8.1 Split Part 12 by behavior

**Scope.** Part 12 has 42 owned files and the largest hunks in `banking.go`. Stage S9 also takes Parts 7, 30, and 31. If review shows that S9 is too big, split Part 12 into four parts:

1. Zero-page and pointer RAM: a455ea7, cc36663, fa79960, b073b1b, 8afd2be.
2. Caller RAM through helpers, polling, and cartridge RAM: 3e8383e, 0bfc790, 8cbae76, 3566dcf, 26ce8ba. Part 7 joins this sub-part.
3. Loops and pointer selection: e70aa75, fcb557f, 2ecfc6b.
4. Retirement and modification of RAM values: a99f7b5, bfff5ec, the RAM part of 8ea317f, and 78a941e.

**Required shared contracts.** The `registers` struct in `banking_cpu.go` and the `ramInputs` type in `banking_ram_set.go`. These files reference each other, so sub-part 1 must add the type definitions that the other sub-parts use.

**Exit conditions.** Each sub-part builds, passes its focused tests, and is a working improvement in the stage measurement. No sub-part leaves unused code. `golangci-lint run` passes for each.

### 8.2 Emulator hints for mappers 9, 10, 11, and 232

**Scope.** The pinned `nesgoemu` catalog (`pkg/mapper/mapperdb` at `v0.0.0-20261027004052-fd5bc4174b48`) has directories for `axrom`, `bnrom`, `camerica`, `cnrom`, `gtrom`, `gxrom`, `mmc1`, `mmc3`, `mxm`, `nina003`, `nrom`, `rainbow`, `unrom512`, and `uxrom`. It has none for MMC2, MMC4, Color Dreams, or Quattro. `docs/bank-quality-resume.md` records that the quality measurements of mapper 232 used a private emulator source.

**Required shared contracts.** New mappers in `nesgoemu`, a new pinned version, and a recorder test for each mapper in `internal/emulation`.

**Exit conditions.** The pinned catalog lists the mappers. `internal/emulation` tests cover each one. `docs/options.md` and `docs/mappers.md` name them.

### 8.3 Split checkpoint 59827e1

**Scope.** Commit 59827e1 changes 83 Go files and has known ROM quality regressions (see `docs/bank-quality-resume.md`). Split it into working parts after the regressions are fixed on the branch:

1. Inferred transfer and bank-effect guards (`call_bank_effect.go`, `inferred_transfer.go`, `inferred_inline.go`).
2. Entry-only markers and parse order.
3. Alias fill (`internal/disasm/alias_entries.go`).
4. Scalar RAM, unary inputs, and input joins.

The guard that turns code which starts with JSR or JMP into unreadable I/O into data also helps unbanked ROMs. It can go to an earlier stage if it builds alone.

**Required shared contracts.** The RAM input types of Part 34 and the parse order of Part 30.

**Exit conditions.** Each sub-part is a working improvement in the stage measurement. No ROM of the resume plan regresses against the previous target.

### 8.4 Split Part 34 by behavior

**Scope.** Part 34 owns 55 files. Commit 064a89d alone has 9 new source files and 12 new test files. If review shows that S14 is too big, split it into: (1) operand protection by known boundaries and deferred calls after literal bank writes; (2) bank registers and RAM reads as function inputs, with two RAM value sets; (3) bounded writes and known bits (2f4316c, 52436fc, a68aa35, 36d9ea0, 4e87fa6, a8d8777).

**Required shared contracts.** `banking_value_source.go` and `banking_ram_inputs.go`.

**Exit conditions.** Each sub-part builds, passes its focused tests, and shows no regression in the stage measurement.

### 8.5 Stage S4 option A

**Scope.** If review of Part 4 blocks S4, add the latch boards to the `main` mapper model instead. The S4 option A probe did this for mappers 11, 30, 34, 66, 71, 79, 111, 180, and 232. It changed `simple.go`, `model.go`, `layout.go`, `mmc1.go`, and `mmc3.go`, and added a `latch.go` file and a replacement `latch_test.go`. It removed `WritePartial` and `ReadBankLatch`, and it rewrote `quattro.go` without unknown registers.

**Required shared contracts.** None. Stage S5 then replaces the adapted code with Parts 4, 5, and 6.

**Exit conditions.** Real ROMs of each new mapper reassemble. The mapper tests pass. MMC2 and MMC4 stay in S5.

## 9. Progress record

Stage S1 is on `main` as `f793210`. Stage S2 is on `main` as `d090c37` ("quality: add quality report for suspicious and missed code", 2026-11-03). No other stage has merged. Commit `62e2028` was the first form of stage S2. It was on local `main` on 2026-11-02 and is not on `main` now. Stage S2 has only `-quality`. Commit `255d6c2` on `main` (2026-11-17) is not a stage: it moves `retrogolint` to `v1.0.14` and changes nine files for the new rules. The emulator and the coverage code are for the measurement branch `measure-coverage`. On 2026-12-10, the branch `measure-coverage` is still at `f793210`, and its worktree has `internal/emulation` and `internal/quality`, which that commit does not have. Thus the measurement code is not committed. Fill in each part when its stage merges. The review refactor of 2026-10-27 is recorded first, because it changes the fixed source.

### Review refactor on the source branch (2026-10-27)

- Status: committed on the source branch as `099b6a9` ("all: remove duplicated code and group struct fields"). Not pushed.
- Base commit: `b9f18ac`
- Included files: 225 files changed, 4606 insertions, 4120 deletions. One file is deleted: `internal/emulation/operand_views.go` (its code moved to `internal/emulation/emulation.go`).
- Changes:
  - Shared helpers replace repeated code in `internal/arch/m6502` (for example `branchTarget`, `samePageNext`, `samePagePrevious`, `knownCode`, `allocateLoopPaths`, `originLoopPaths`, `precedingInstructions`, `previousInstructions`, `readSplitTableEntry`, `retireObsolete`), `internal/disasm` (`sortedUnique`, `viewKey`, `requeueEntry`), `internal/quality` (`sortedSet`, `setDifference`, `measureStarts`), `internal/mapper` (`checkPRGSize`, `checkSubmapper`, Snapshot register helpers, `registerMask` and `registerBase` in `simpleModel`), and `internal/emulation` (the `executed` type, `withoutCode`).
  - Struct fields are grouped by responsibility, with blank lines between groups: `mappingExplorer`, `callSummary`, `Arch6502`, `splitDispatch`, `Disasm`, `programMerger`, `Report`, `Coverage`, `Comparison`, `Mapper`, `simpleModel`, `recorder`, and others. Their constructors use the same groups.
  - Composite literals in branch code have one field on each line. Named constants replace repeated opcodes, masks, and register addresses.
  - Test helpers replace repeated setup in the mapper, disasm, quality, emulation, and pipeline tests.
  - Behavior changes: none. Only the wrapped text of two quality report write errors changed.
- Checks that ran (each with a memory cap, `GOWORK=off`):
  - `make lint`: `golangci-lint run` reported 0 issues; `retrogolint` printed nothing.
  - `make test`: all 21 packages passed with `-race`.
  - Output comparison: binaries of `b9f18ac` and of the refactored tree disassembled 29 ROMs of mappers 1, 2, 3, 4, 7, 9, 11, 30, 34, 66, 71, 79, 111, 180, and 232 (two ROMs for each mapper, one ROM for mapper 180) to ca65 output.
- Results: all checks passed. The output of all 29 ROMs was byte-identical, with the same exit status.
- Commit check: before the commit, a review read the full diff. The staged diff had the same 225 files and line counts as the tested tree. `git diff --cached --check` printed nothing. The committed tree is the tested tree.

### Part 1: Quality measurement library

- Status: signal files merged (stage S2). Coverage files on the measurement branch, for stage S12.
- Target commit: `d090c37` on `main`
- Included files in S2: `flow.go`, `missed.go`, `physical.go`, `quality.go`, `expansion_test.go`, `indirect_test.go`, `physical_test.go`, and `quality_test.go` of `internal/quality`. `internal/mapper/expansion.go` with the constants that this part needs (see "Later stages" in Part 20).
- Checks that ran: see Part 20.
- Results: passed. See Part 20.

### Part 2: Emulation recorder and nesgoemu dependency

- Status: on the measurement branch, not committed. Planned for stage S12.
- Target commit: -
- Included files on the measurement branch: `go.mod`, `go.sum`, `internal/emulation/emulation.go`, `internal/emulation/emulation_test.go`, and `internal/emulation/operand_views_test.go`.
- Not included: `internal/emulation/camerica_test.go` and `internal/emulation/nina003_test.go` (Part 27), `internal/emulation/gtrom_test.go` (Part 38).
- Checks that ran: `go.mod` has no `replace` line. See Part 20 for the other checks.
- Results: passed. See Part 20.

### Part 3: Stop tracing at KIL opcodes

- Status: merged (stage S1), local `main` only, not pushed
- Target commit: `f793210` ("m6502: stop code tracing at kil opcodes") on `main` at `8e3efb7`. `main` moved by one Makefile commit since the plan base `7551dcd`. This record first named `3585045`. That commit is not on `main`. `f793210` has the same parent and adds three lines to `internal/disasm/halt_test.go`.
- Included files: `internal/arch/m6502/m6502.go` (the KIL condition of 8d82c00), `internal/disasm/halt_test.go` (final text of `099b6a9`). The test calls `testProgram` with ca65 NES options, because `newNESTestProgram` of the refactor is not on `main`.
- Checks that ran (isolated worktree of `main`, `GOWORK=off GOPROXY=off`, memory cap 4G): `TestDisasmStopsAtKIL` fails without the fix and passes with it. `make lint`: 0 issues. `make test`: all packages pass with `-race`. `git diff --cached --check` printed nothing.
- Results: passed. No stage measurement (the plan starts it after S1).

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

- Status: `-quality` merged (stage S2). `-quality-frames` on the measurement branch, not committed.
- Target commit: `d090c37` on `main`. The commit has the 16 files of S2: the eight files of Part 1, `internal/mapper/expansion.go`, `internal/options/options.go`, `internal/pipeline/pipeline.go`, `internal/pipeline/quality_test.go`, `README.md`, `docs/options.md`, and `go.mod` and `go.sum` with the `retrogolib` pin `955419e`.
- Base: `main` at `f793210`. S2 changes `README.md`, `docs/options.md`, `internal/options/options.go`, and `internal/pipeline/pipeline.go`. S2 adds `internal/pipeline/quality_test.go`.
- The measurement branch has these changes from the source. Stage S12 must keep them:
  - `emulation.Run` returns an error above 216000 frames (one hour at 60 frames each second). Before this limit, `-quality-frames 100000000000` used all memory, because the input scripts allocate their events before the run starts.
  - `emulation.Run` returns an error when the context is canceled. Before this change, an interrupted run printed a partial report as if it were complete.
  - `docs/options.md` states the one-minute limit for each script and that a script can stop early. A request for 200000 frames gave 6810 frames in one minute, with exit status 0.
  - `internal/pipeline/quality.go` names the timeout as `qualitySampleTimeout`.
  - Struct field groups and multi-line literals in `internal/emulation` and `internal/quality`.
- Later stages:
  - Stage S4 must move the constants of `expansion.go` to `nina003.go` and `gtrom.go`.
  - Stage S12 must replace the shim in `internal/disasm/executed.go`, add the `Emulate` lines, the two tests of Part 19, the `docs/options.md` text about `-emulate`, and the `EmulateFrames` line of `internal/cli/cli.go`.
  - Stage S12 must sort the fields of the new structs and their literals alphabetically in each group (`.claude/go-standards.md`). On the measurement branch, only `internal/pipeline/pipeline.go` and the files that S2 shares in `internal/quality` are sorted.
  - Stage S12 must examine `internal/emulation/emulation.go`. Its comments state that a direct transfer in the same mapping window is not a start. The code records a start after each `jmp` and each taken branch. Find which one is correct before the starts become analysis hints.
- Open items of `-quality` in S2: the option does nothing on CHIP-8, without a message. With `-binary`, the report counts padding as data.
- Checks that ran for S2 on 2026-11-03 (memory cap 4G, `GOWORK=off`):
  - `make build`. `make test`: all packages pass with `-race`. `make lint`: `golangci-lint run` reported 0 issues; `retrogolint` printed nothing.
  - `go mod tidy -diff` printed nothing. `go list -deps ./...` does not list `nesgoemu`.
  - `-quality-frames` returns "flag provided but not defined" and exit status 1.
  - On all 14 ROMs of the table below, the assembly and the exit status are byte-identical to the pin commit. All 14 ROMs reassemble with `-verify`.
  - The binary is 6591188 bytes. The binary of the pin commit is 6466219 bytes. The binary with the emulator is 10294222 bytes.
- Checks that ran for the measurement branch on 2026-11-03: `make build`, `make test`, and `make lint` passed. `-quality-frames 300` returned exit status 0 on all 14 ROMs.
- Stage measurement of `62e2028`, with the earlier pins: one ROM at a time, memory cap 3G, `GOMAXPROCS=4`, `-quality-frames 300`, with `-verify`. S2 adds an option and does not change the analysis, so the check compares the output with `main` at `f793210`.
- Results: passed. On all 14 ROMs, the output of the candidate is byte-identical to `main`, without and with `-quality-frames`. All 14 ROMs reassemble. On 2026-11-03, the measurement branch with the new pins (`nesgoemu` `v0.0.0-20261103051526-30a961334786`, `retrogolib` `v0.0.0-20261030202147-ad3362adabac`) gave the same 14 coverage values. That run did not use `-verify` and did not measure time or RSS. The maximum RSS without `-quality-frames` changed by less than 13%. The table is the coverage baseline for later stages. The checksum is the first 12 digits of the SHA-1 of the complete `.nes` file, not of the PRG data.

| ROM | Mapper | SHA-1 | Sampled coverage | Time with sample (s) | Maximum RSS with sample (KiB) |
|-----|--------|-------|------------------|----------------------|-------------------------------|
| 10-Yard Fight | NROM | `6416170dd2b2` | 100.00% | 4.47 | 49444 |
| 1942 | NROM | `1fc8410c2714` | 35.16% | 3.45 | 48800 |
| 720 Degrees | MMC1 | `6a7533cd7491` | 85.82% | 3.84 | 85692 |
| Abadox | MMC1 | `e20d3f4fefa0` | 37.75% | 3.61 | 80456 |
| Addams Family (Pugsley's) | MMC1 | `4fc0d34e3914` | 76.84% | 3.28 | 94784 |
| 1943 | UNROM | `443d235fbdd0` | 97.98% | 4.06 | 87464 |
| 3-D WorldRunner | UNROM | `75b6cc94a952` | 45.94% | 3.58 | 79772 |
| L'Abbaye des Morts | UNROM | `9f5f5232f611` | 97.20% | 4.11 | 83884 |
| 8 Eyes | MMC3 | `fddc581f9837` | 72.47% | 4.81 | 96052 |
| Adventure Island 3 | MMC3 | `9f8d51762125` | 43.28% | 4.67 | 95980 |
| Adventure Island II | MMC3 | `f53fd2b03cfc` | 41.74% | 5.17 | 94468 |
| Aladdin | AxROM | `3c15a0e5d3d6` | 87.56% | 3.33 | 124940 |
| Arch Rivals | AxROM | `5b530e973604` | 58.30% | 3.16 | 80332 |
| Battletoads-Double Dragon | AxROM | `61832d0f955c` | 31.93% | 4.22 | 119948 |

Six `main` values are higher than in the S5 probe table of section 1: 720 Degrees (85.7%), Addams Family (74.2%), L'Abbaye des Morts (93.3%), 8 Eyes (67.4%), Adventure Island 3 (42.1%), and Adventure Island II (38.9%). The probe used an older `main`. The cause of the differences was not examined. The `retrogolib` pin commit `955419e` changes two values of this table: 720 Degrees falls to 85.75% (3916 to 3913 decoded starts) and Addams Family (Pugsley's) falls to 76.80% (3822 to 3820). All lost starts became raw code, and the missing counts do not change. In 720 Degrees, the lost starts are at `$EC6E`, `$EC75`, and `$EEED`. A new data label at `$EEEE` causes the loss at `$EEED`. The cause of the other two was not found. These losses need the acceptance of the user (rule 6). Compare later stages with this table, and not with the probe table. Use the two new values for these ROMs.

### Part 21: Documentation and final audit

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 22: Mapper 180: inverted UNROM

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 23: Mapper 71: Camerica and Fire Hawk

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 24: Mapper 79: NINA-003 and NINA-006

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 25: Single PRG bank boards map at power-on

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 26: Execution evidence at CPU addresses and quality report extensions

- Status: planned for stage S12. The quality files, `internal/mapper/instruction_location.go`, and the operand views of `internal/emulation` are on the measurement branch, not committed.
- Target commit: -
- Included files: see Parts 1 and 2.
- Checks that ran: see Part 20.
- Results: passed on the measurement branch. See Part 20.

### Part 27: Emulator hints for mappers 71 and 79

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 28: Output record fixes

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 29: Evidence for inferred entries

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 30: Bank-view parse order and speculative return checks

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 31: RAM join performance

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 32: Inline readers, branch conditions, and computed RTS targets

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 33: Table dispatch extensions and ROM-table callbacks

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 34: Caller RAM sources and value precision

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 35: RAM interrupt handlers

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 36: Module vectors and copied return code

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 37: Inline-call continuation

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 38: Mapper 111: GTROM

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 39: Mapper 232: Quattro

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 40: Code copied to RAM

- Status: planned
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 41: Bank output origin by instruction quality

- Status: planned for stage S6. `unmatched_views.go` is planned for stage S12. The measurement branch has the quality files of this part, not committed.
- Target commit: -
- Included files: -
- Checks that ran: -
- Results: -

### Part 42: Checkpoint 59827e1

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
| 6e7f614 | fixes | 21 |
| 00bee78 | m6502: accept direct transfer evidence for inferred entries | 29 |
| 74740f3 | mapper: support inverted unrom bank switching | 22 |
| 4163b6e | m6502: reject inferred entries into erased rom tails | 29 |
| 30a607a | disasm: reject guessed table entries into erased rom | 29 |
| 344eff0 | mapper: support camerica bank switching | 23 |
| 97afbdc | quality: review changes to sampled raw overlaps | 26 |
| 1aa203f | update | 32 |
| 9c27c55 | disasm: ignore stale branch references in raw records | 28a |
| 8ce02c6 | disasm: preserve overlapping records when splitting labels | 28b |
| a12be1b | disasm: retain known instruction evidence across rounds | 30 |
| ed00410 | disasm: protect instruction operands from late call targets | 30 |
| d079d31 | m6502: read split pointer tables from decoded instruction bytes | 33 |
| 412c571 | m6502: keep adjacent branch conditions on known paths | 32 |
| 9bc307a | m6502: request register inputs for computed rts targets | 32 |
| 4063934 | m6502: follow banked interleaved jump tables | 33 |
| c232b72 | m6502: follow ram interrupt trampolines | 35 |
| 46c689c | m6502: infer interrupt callbacks from rom tables | 33 |
| 3a84c43 | quality: measure executed cpu address coverage | 26 |
| 556d969 | disasm: keep execution evidence at its cpu address | 26 |
| eb1af37 | emulation: enable camerica hints with published emulator support | 27 |
| e7bb76e | jumpengine: stop inferred tables at executed opcodes | 26 |
| 321fb0a | m6502: record interrupt targets copied by loops | 35 |
| b082c34 | quality: explain output at lost sample locations | 26 |
| f6c33eb | m6502: retain interrupt entries at exploration limit | 35 |
| a1cf042 | m6502: validate bank returns from speculative paths | 30 |
| 064a89d | m6502: track caller ram sources across banked calls | 34, 35 |
| b3f6753 | m6502: follow indirect ram interrupt callbacks | 35 |
| 5867f89 | m6502: retain ram interrupt origins through inferred entries | 35 |
| c3035b9 | quality: measure operand conflicts at executed cpu addresses | 26 |
| 2f4316c | m6502: preserve common ram bits after uncertain stores | 34 |
| 52436fc | banking: bound ram writes and distinguish branch cpu addresses | 34 |
| a68aa35 | m6502: preserve saved stack values across bounded ram writes | 34 |
| 2d3311e | mapper: support nina-003 and nina-006 prg banking | 24 |
| 3b88474 | m6502: recover stepped pointer-table dispatches | 33 |
| 5bf86d9 | m6502: follow high-byte-first pointer tables | 33 |
| 36d9ea0 | m6502: preserve known bits through counter changes | 34 |
| 709bd06 | m6502: follow ram interrupt prologues and parallel assignments | 35 |
| 4e87fa6 | m6502: retain known bits through adc and sbc | 34 |
| 72873f0 | mapper: map single prg banks at power-on | 25 |
| 43071a1 | m6502: follow bounded rom data pointer tables | 33 |
| a8d8777 | m6502: bound partial zero-page indexed stores | 34 |
| dc51353 | m6502: recover module vectors and copied return code | 36 |
| cc3f1dd | banking: preserve inline reader pointers and boundaries | 37 |
| 8233918 | quality: score bank views and identify unmatched decoded origins | 41 |
| 4cf735b | banking: discover module vectors and preserve mapped roots | 36 |
| a1fa012 | disasm: parse module exports after jump tables | 36 |
| 88ba32e | deps: update nesgoemu and verify mapper 79 tracing | 27 |
| 594aae0 | mapper: support gtrom banking and control reads | 38 |
| c27a34b | m6502: reuse shared ram pages during flow joins | 31 |
| ed87e02 | mapper: add quattro block banking and preserve banked roots | 39 |
| f5917e7 | m6502: follow copied ram bank trampolines | 40 |
| 164c707 | m6502: follow ram branches and resume rom calls | 40 |
| 61f6214 | m6502: resume after inline call operands | 37 |
| 319b2b0 | m6502: reuse unchanged ram joins | 31 |
| 59827e1 | m6502: checkpoint scalar ram and bank entry analysis | 42 |
| b9f18ac | update | excluded (planning documents) |
| 099b6a9 | all: remove duplicated code and group struct fields | review refactor; its hunks go with the parts that own each file (section 5) |

## 10. Open items from the audit of 2026-12-10

The audit examined the source branch at `82f23d8` and `main` at `255d6c2`. It changed no commit. Each item gives the evidence, the proposed change, a priority, and the check that shows the item is done.

### 10.1 Merge `main` into the source branch

- **Priority:** high. Do this before the next stage extraction.
- **Evidence:** the merge base of the source branch and `main` is `f793210`. `git merge-tree --write-tree HEAD main` on 2026-12-10 reports 13 files with conflicts: `docs/options.md`, `go.mod`, `go.sum`, `internal/mapper/expansion.go`, `internal/options/options.go`, `internal/pipeline/pipeline.go`, `internal/pipeline/quality_test.go`, and in `internal/quality` the files `expansion_test.go`, `flow.go`, `indirect_test.go`, `physical.go`, `quality.go`, and `quality_test.go`. These are the files of stage S2, which `main` has in a different form than the source.
- **Effects of the difference:**
  - The source branch has the `retrogolib` pin `ea8b2c3`. `main` has `955419e`, which changes the output (section 3). The corpus reports of `docs/bank-quality-resume.md` use the old pin.
  - The source `Makefile` has `retrogolint` `v1.0.13`. `main` has `v1.0.14`. With `v1.0.14`, the source branch had 64 violations of the rules `codequality-func-literal-multiline` and `codequality-struct-literal-multiline`. The audit corrected 53 of them in 27 files that only the branch changes. The other 11 are in eight files that `255d6c2` corrects on `main`: `internal/cli/cli_test.go`, `internal/consts/consts.go`, `internal/disasm/banks_test.go`, `internal/disasm/disasm.go`, `internal/pipeline/pipeline_test.go`, `internal/romconfig/expression_test.go`, `internal/symbols/manager_test.go`, and `internal/vars/vars.go`. The merge brings these corrections.
- **Proposed change:** merge `main` into the source branch when the user requests it. For each S2 file, keep the text of `main` and add the branch hunks that later stages need (`-emulate`, `-quality-frames`, coverage). Then run the corpus again for a new baseline, because the pin changes the output.
- **Done when:** `git merge-base main HEAD` is the head of `main`, `make lint` passes with `retrogolint` `v1.0.14`, `make test` passes, and `go mod tidy -diff` prints nothing.

### 10.2 Assign the commits after `099b6a9` to parts

- **Priority:** high for the plan. It does not block stages S3 to S18.
- **Evidence:** `git log --no-merges 099b6a9..82f23d8` has 29 commits: two commits of `main` (`8e3efb7`, `f793210`), six commits that change only documents, and 21 commits that change code. `git diff --shortstat 099b6a9 82f23d8 -- internal` gives 82 files, 6186 insertions, and 248 deletions (39 new files, 43 changed files). No part of section 6 and no row of section 7 names these commits.
- **Commits without a part:**

| Commit | Title |
|--------|-------|
| 2824580 | disasm: preserve instruction owners in fallback paths |
| e00d882 | m6502: preserve ram record inputs across loops |
| 4a74d2f | m6502: preserve rom cursors across stream dispatch loops |
| f94c108 | disasm: preserve indirect targets at pointer table boundaries |
| 8917abb | disasm: retain bank inputs and indirect callback paths |
| 4bbf279 | m6502: follow interrupt callback control flow |
| 0b34698 | qualityprobe: add sample, measure, and compare tool for quality corpus runs |
| 39db19c | m6502: infer callback words from register arguments of helpers |
| 1fcc2fd | m6502: follow interleaved dispatch when only the even alignment is valid |
| 827ca54 | m6502: follow word tables that a caller loads for a jump helper |
| 9e14daf | m6502: record interrupt jumps when the opcode store is separate |
| d8b2db3 | m6502: decode inline switch helpers that do not return |
| af3c762 | m6502: keep code after calls of helpers that jump to their return address |
| a62b042 | jumpengine: continue external table scans after a zero first word |
| a368bc3 | m6502: check the path after a branch first in the bank code probe |
| b72f139 | disasm: follow callback targets that other bank views store |
| 9b3499c | m6502: keep loop counters in loop bodies and inline readers through helpers |
| f0129e4 | m6502: keep exact inputs of far-call and jump helpers |
| 62088f3 | m6502: continue after wait loops of functions that save the stack pointer |
| f1dbc89 | m6502: keep exact inputs of helpers that call a bank helper |
| 4e4b84f | m6502: follow script tables when an indirect jump uses the data |

- **Proposed change:** select a new fixed source, read each patch, and add parts 43 and higher with their stages. The six commits of 2026-10-28 build on the checkpoint `59827e1` (Part 42, stage S19). `docs/bank-quality-resume.md`, section 5, has the measured results of these stages. `0b34698` adds only `internal/cmd/qualityprobe`. It is a tool for measurements, so it can go with the measurement branch or with stage S12.
- **Test names:** the focused checks of this plan use the test names of `099b6a9`. One name changed after that commit: `TestInterruptPointerRejectsUncertainPrefixes` (Part 35) is `TestInterruptPointerRejectsUnsupportedPrefixes` at `82f23d8`. When the fixed source moves, run the name check again for each `-run` pattern.
- **Done when:** each of the 21 commits has a part, a stage, and a row in section 7, and a script confirms that each test name in a `-run` pattern exists in the new fixed source.

### 10.3 Commit the measurement branch

- **Priority:** medium.
- **Evidence:** see the first paragraph of section 9. The measurement code is only in the worktree of `measure-coverage`. Section 3 requires this branch for each stage measurement from S3 on.
- **Proposed change:** when the user requests it, commit the worktree state as the one commit that section 3 describes, then merge `main` at `255d6c2` into the branch.
- **Done when:** `git log main..measure-coverage` shows the measurement commit, and the gates of section 3 pass on the branch.

### 10.4 Known differences between the source and the measurement branch in `internal/emulation`

- **Priority:** low. Stage S12 takes these files from the measurement branch (section 3).
- **Evidence at `82f23d8`:**
  - `emulation.Run` returns no error when the context is canceled or when the wall-clock limit ends the run. A run with `Frames: 100000` and a limit of 300 ms returned 53 frames and a nil error. Part 20 in section 9 records that the measurement branch corrects the canceled case and adds a frame limit.
  - `qualityprobe sample -frames 2000000 -timeout 1s` printed a sample of 194 frames with exit status 0. `corpus.sh` keeps a sample file when it exists. Thus a sample that a slow run cut can stay under the name of the full frame count.
  - The comments in `emulation.go` (lines 85-90, 153, and 346-349) state that a direct transfer in the same window is not a start. The code records a start for each instruction that does not follow the previous one. `TestRunRecordsStarts` asserts that the target of a direct `jmp` is a start. Thus the code is the intended behavior and the comments are wrong. This answers the question that Part 20 leaves for stage S12.
- **Proposed change:** in stage S12, keep the corrections of the measurement branch, return an error (or a `Truncated` result that the caller reports) when the wall-clock limit ends a run, and correct the three comments.
- **Done when:** a test shows an error or a truncation report for a run that the time limit ends, and `qualityprobe sample` returns a non-zero exit status for a cut sample.
