# Banked NES disassembly: resume plan

## 1. Read this first

Handoff date: 2026-10-28. Branch: `bank-views-emulation`. Completed checkpoints are `2824580` for entry order, `e00d882` for RAM record inputs, and `4a74d2f` for stream loops. This revision completes the table-boundary stage. All 63 completed reports preserve the preceding checkpoint, and the final full gate passes. Dizzy decodes all 4,387 sampled starts. Quattro Sports recovers seven older losses. Cosmic still times out, and six reports still regress against the accepted baseline. The quality goal is incomplete.

Read section 5 for current validation, section 10 for the next steps, and sections 12-15 for the file lists. The latest source identity is `table-boundary-20261028/commit-source-manifest.json`, with 470 input hashes. The native manifest differs only in the later source-confidence regression test; production code is equal. `dispatch-20261028/commit-source-manifest.json` identifies the stream-loop stage; its native manifest differs only in two tests. `initializer-20261028/production-source-manifest.json` identifies the record-input stage; `resume-20261028/fallback-commit-source-manifest.json` identifies the entry-order stage. Documentation is outside these source manifests.

The objective is to improve static disassembly of NES ROMs that change PRG banks. Keep exact reassembly. Use execution samples to measure the result. A sample must not become a static-analysis hint unless the run is explicitly marked as hinted.

Commit `59827e1` is a checkpoint of unfinished work. It contains all 83 then-pending Go files: 4,153 added lines and 217 removed lines. `GOWORK=off make lint test` passed on that exact source, including race tests. All 476 source input hashes and index blobs were checked. The working tree was clean after that commit. The resume investigation uses the current source and does not assume that these earlier checks cover later changes.

Known ROM quality regressions remain. Do not report the checkpoint as a completed quality phase. Do not use the older coverage percentages below as measurements of `59827e1`.

The transfer snapshot archive is `/tmp/retrodisasm-resume-20261028.tar.gz`. Copy it and its adjacent `.sha256` file before the old PC or `/tmp` is cleared. It contains the branch bundle at `0b935e4`, a patch for tracked changes, the three then-untracked Go files, the earlier document, and selected evidence. It also contains the earlier `59827e1` archive. ROM files, compiled tools, and the local wiki copy are excluded. Section 11 lists both archive layouts.

That archive is fixed at the handoff before the final corpus run and stage commit. It restores the candidate code before the comment correction. This repository document has later results. Transfer the latest branch and document as well when available. Keep the newer document if the archive has an older copy.

The earlier `/tmp/retrodisasm-resume-59827e1.tar.gz` is historical. Its bundle ends at `59827e1`. It cannot restore the current HEAD or the current unfinished changes by itself.

## 2. Start on another PC

1. Copy the current archive and its `.sha256` file. Check the archive checksum. Extract into a new scratch directory.
2. Clone `retrodisasm.bundle` with branch `bank-views-emulation` into a new checkout. The bundle ends at `0b935e4`. No push is required.
3. In that new, clean checkout, run `git apply --check` on `worktree.patch`, then apply it. Copy the files under `untracked/` to the same relative paths. The patch includes the document at transfer time. Keep any later document separately. Do not apply the patch over an existing working tree.
4. Read `AGENTS.md` and its applicable `.claude` guidance. The old absolute guidance path can differ on the new PC. The shared source was `code.cornel.contact/ai/aidotfiles`.
5. Check `git status --short`, `git rev-parse HEAD`, and `go.mod`. Check the restored files against `working-files-sha256.json`. Preserve any later local changes. Do not reset, restore, stash, clean, or overwrite work.
6. Extract the nested historical archive. It supplies `cases.json`, the 64 accepted baseline reports, the frozen emulator, and the original helper tools. Install the tool versions below. Restore the ROM corpus separately under `internal/testroms/nes`. Use PRG checksums to verify the ROMs.
7. Read sections 5, 8, 9, and 12-15. Check whether the checkout contains all completed stages. Continue with target 2 in section 10. The fixed archive needs the later source and results; it does not contain these completed stages.

`current-cases.json` in the new archive gives relative paths to the accepted, fresh HEAD, intermediate, and latest pilot reports. A missing current report is recorded as `null`. Use this index instead of guessing old absolute paths. Its `accepted` paths refer to the historical archive after extraction beside the new archive directory.

For later source checkpoints, make a new branch bundle after the stage commit. Copy that bundle, this document, and the later evidence directories with the fixed archive. Clone the new bundle into a new checkout; do not apply the old patch to that checkout. The fixed archive still supplies its historical reports, samples, and frozen emulator.

```sh
git bundle create /tmp/retrodisasm-latest.bundle bank-views-emulation
git bundle verify /tmp/retrodisasm-latest.bundle
git clone -b bank-views-emulation /path/to/retrodisasm-latest.bundle /path/to/new-checkout
```

Example, with paths selected for the new PC:

```sh
tar -xzf /path/to/retrodisasm-resume-20261028.tar.gz -C /path/to/scratch
git clone -b bank-views-emulation /path/to/scratch/retrodisasm-resume-20261028/retrodisasm.bundle /path/to/retrodisasm
cd /path/to/retrodisasm
git apply --check /path/to/scratch/retrodisasm-resume-20261028/worktree.patch
git apply /path/to/scratch/retrodisasm-resume-20261028/worktree.patch
cp -a /path/to/scratch/retrodisasm-resume-20261028/untracked/. .
tar -xzf /path/to/scratch/retrodisasm-resume-20261028/previous-handoff.tar.gz -C /path/to/scratch
```

The historical archive uses relative paths in `cases.json`. `baseline` names a report at `319b2b0`; `current` names a pilot report at `59827e1` when one exists. Each entry records the ROM path, sample frame count, and PRG checksum. The original files under `artifacts/` retain old absolute paths for provenance. The new evidence is under `evidence/resume-20261028/`. Its runners and report-pair files also contain old absolute paths. Adapt those paths before use. Do not change the report contents or replace the saved samples.

The large `latest-state.json`, `current-goal-progress.json`, and the newer `state.json` are investigation history. Some fields are stale. Use the dated validation table in section 5 and the named result files. The latest seven-ROM pilot has finished. Do not attempt to resume old terminal session IDs on another PC.

## 3. Tools and dependencies

| Item | Recorded value |
|---|---|
| Go language version | `1.25.0` in `go.mod` |
| `nesgoemu` pin | `v0.0.0-20261027004052-fd5bc4174b48` |
| `retrogolib` pin | `v0.0.0-20261019010930-ea8b2c344b4e` |
| `golangci-lint` | `v2.15.0`, from the Makefile |
| `retrogolint` | `v1.0.13`, from the Makefile |
| Exact pilot reassembly | `ca65` and `ld65` on `PATH` |
| Other output checks | `asm6`, `nesasm`, and the repository's `retroasm` path; inspect assembler tests for discovery rules |
| Profile reader | A standalone `pprof` was used; `go tool pprof` was unavailable in the old environment |
| Reference copy | `/home/user/go/src/github.com/cornelk/nesdevwiki/content` on the old PC |

Use `GOWORK=off` to exclude workspace replacements. Keep local module replacements out of committed `go.mod` and `go.sum`.

The pinned emulator does not support mapper 232. Measurements used the frozen `quattro-emulator-source` with a private module file, `quattro-probe.mod`. That source is in the archive. It is the dependency source used for the measurements; it is not a dependency update proposal.

The live `nesgoemu` checkout has staged and unstaged user work, including mapper 232 files. Do not commit, discard, or overwrite that work. Do not substitute its current contents for the frozen measurement dependency without checking the sample again. Earlier user messages said emulator changes were pushed, but a push alone does not change the dependency pin or prove mapper 232 support.

The local wiki includes `wiki/G/GTROM.md`. Use the copy for board register details. Do not infer PRG selection from a mapper number alone. Distinguish PRG bits, CHR bits, RAM enable/mode bits, mirrored ports, and bus-conflict behavior.

## 4. Code map and completed work

| Area | Start here | Constraint |
|---|---|---|
| Mapper state and PRG views | `internal/mapper`, `view.go`, `view_write.go` | A CPU address can select different physical PRG bytes. |
| Static bank exploration | `internal/arch/m6502/banking.go` and adjacent `banking_*.go` | Keep mapper state, CPU values, RAM values, call context, and evidence strength. |
| RAM model | `banking_ram.go`, `banking_ram_values.go`, `banking_ram_inputs.go` | Track values, possible writes, supplied inputs, and entry references separately. |
| Copied RAM code | `banking_ram_transfer.go`, `banking_ram_control.go` | Follow RAM branches and PRG calls; resume with the correct RAM return continuation. |
| Scalar and computed inputs | `banking_scalar_ram.go`, `banking_unary_input.go`, `banking_unary_bit.go` | Resolve caller inputs before an operation loses the needed source. |
| Input variants | `banking_input_variants.go`, `banking_ram_inputs.go` | Preserve common known bits after the variant limit. |
| Code entry discovery | `banking_dispatch_entries.go`, `banking_split_interleaved.go` | Keep valid table entries even when the current index selects one entry. |
| Speculative targets | `banking_probe.go`, `banking_probe_alignment.go`, `banking_inline_probe.go`, `banking_stack_probe.go` | Plausibility is weaker than execution evidence. |
| Parser and entry priority | `internal/disasm/parser*.go`, `banks.go` | An entry boundary does not prove that its control flow was explored. |
| Alias output | `internal/disasm/alias_entries.go`, merger code | Decode at the selected output origin. Preserve code, operands, and explicit data. |
| Inferred calls | `call_bank_effect.go`, `inferred_transfer.go`, `inferred_inline.go` | A preceding bank helper can invalidate a call target in the current bank. |
| Measurements | `internal/quality` | Keep physical evidence separate from evidence at a CPU address. |
| Samples | `internal/emulation` | Preserve both executed opcode views and operand views. |

Useful commit boundaries, in order:

| Commit | Result |
|---|---|
| `2d3311e` | NINA-003/006 mapper 79 PRG banking |
| `3b88474`, `5bf86d9` | Stepped pointer dispatch and high-byte-first tables |
| `36d9ea0`, `4e87fa6` | Known bits through counters and ADC/SBC |
| `709bd06` | RAM interrupt prologues and parallel assignments |
| `72873f0` | Single PRG bank mapping at power-on |
| `43071a1`, `a8d8777` | Bounded ROM data pointers and partial zero-page indexed stores |
| `dc51353`, `cc3f1dd` | Module vectors, copied return code, inline reader pointers and boundaries |
| `8233918` | Bank scoring and unmatched decoded origin evidence |
| `4cf735b`, `a1fa012` | Module vectors and export parsing after jump tables |
| `88ba32e` | Emulator pin update and mapper 79 tracing verification |
| `594aae0` | GTROM mapper 111 banking and control reads |
| `c27a34b` | Reuse shared RAM pages during joins |
| `ed87e02` | Mapper 232 block banking and banked roots |
| `f5917e7` | Copied RAM bank trampolines |
| `164c707` | RAM branches, PRG calls, and RAM return continuations |
| `61f6214` | Resume after inline call operands |
| `319b2b0` | Reuse unchanged RAM joins; last full corpus baseline |
| `59827e1` | Checkpoint scalar RAM, common-bit input joins, entry evidence, call confidence, and alias work |

`docs/work-branch-changes.md` is a separate staged merge plan. Its current fixed source is `099b6a9`, as recorded in section 1 of that plan. Its merge stages are not the current quality work queue.

## 5. Measurement rules and results

### Acceptance rules

- Exact reassembly is required. It does not prove correct code discovery: raw bytes also reassemble exactly.
- Compare the same PRG checksum, ROM size, measurement version, sample, and hint mode. The current measurement version is 4. `quality.Compare` rejects incompatible reports.
- Use unhinted static runs for static quality work. The pilot adapter passes `0` as the hint-frame argument. Hinted runs are separate evidence.
- Require no lost decoded physical starts, no lost decoded CPU views, and no new physical or CPU operand conflicts. A large gain cannot offset one loss.
- Inspect `Comparison.NeedsReview()`. Warnings, unobserved code changes, raw overlap changes, and output view changes need review even when `Regressed()` is false.
- Keep decoded instructions, raw code, missing code, and overlaps separate. A raw record does not count as a decoded instruction.
- One physical PRG start can have several CPU origins. A decoded alias at the wrong origin does not prove the executed CPU view was recovered.
- Preserve losses in `LostUnmatchedDecoded`. Physical decode at an unmatched origin still gives evidence; do not remove a loss from the gate because its origin was unmatched.
- `CleanInstructionScore` is a lower score bound with two score deviations. It penalizes small samples. It is a heuristic, not proof that bytes are code.
- `PreservesDecodedBank` checks physical starts and bytes. It does not prove the CPU origin is correct. Use it with view evidence.
- `OutputIssues` and `LossDetails` help identify the instruction that owns a lost byte. Older reports can omit this detail.
- Do not add ROM names, numeric fingerprints, whitelist exceptions, weaker comparison rules, or sample-derived static hints to make a result pass.

The quality package is useful and has already been extended for these distinctions. Extend it again only when a measured failure needs evidence that it cannot express. Add a behavior test for the distinction. A single aggregate score is not a sufficient acceptance gate.

### Last complete corpus: `319b2b0`

The run covered 46 ROMs and 64 reports. All 46 ROMs reassembled exactly. All 64 reports were completely equal to the preceding `61f6214` reports. The status table selects the largest recorded sample for each PRG checksum: 143,106 of 168,658 sampled physical starts decoded, with 47 conflicts. These are sampled coverage counts, not the percentage of project work completed.

| Mapper | ROMs | Decoded / sampled starts | Coverage | Conflicts |
|---|---:|---:|---:|---:|
| 1 | 1 | 1,128 / 1,128 | 100.00% | 0 |
| 4 | 1 | 3,856 / 3,975 | 97.01% | 3 |
| 7 | 2 | 3,238 / 3,267 | 99.11% | 0 |
| 66 | 1 | 2,251 / 2,251 | 100.00% | 0 |
| 71 | 12 | 40,329 / 41,335 | 97.57% | 5 |
| 79 | 15 | 33,145 / 36,162 | 91.66% | 5 |
| 111 | 10 | 34,869 / 37,928 | 91.93% | 30 |
| 180 | 1 | 555 / 555 | 100.00% | 0 |
| 232 | 3 | 23,735 / 42,057 | 56.44% | 4 |

### Checkpoint pilots: `59827e1` against `319b2b0`

All completed pilots below reassembled exactly. The full 46-ROM corpus was not repeated for this checkpoint. Counts are per saved sample. Physical and CPU losses have the same counts in these cases.

| Case | Lost starts | Gained CPU starts | New physical / CPU conflicts |
|---|---:|---:|---:|
| Bee 52, `m071-0` | 0 | 0 | 0 / 0 |
| Fantastic Adventures of Dizzy, `m071-5`, both samples | 58 each | 0 each | 0 / 0 |
| Deathbots, `m079-1`, both samples | 0 | 191 each | 0 / 0 |
| Kirby, 120 frames | 0 | 21 | 0 / 0 |
| Kirby, 600 frames | 3 | 110 | 2 / 2 |
| Linus, `m071-7` | 0 | 0 | 0 / 0 |
| The Incident, `m111-3` | 1 | 29 | 0 / 0 |
| Swords and Runes, `m111-8` | 1 | 384 | 1 / 1 |
| Quattro Arcade, `m232-1` | 0 | 5,641 | 1 / 1 |
| Quattro Sports, `m232-2` | 91 | 3,739 | 5 / 5 |

Cosmic Spacehead has no completed report for the final checkpoint. Earlier broad work and the CPU-join-only candidate reached a 300-second deadline. The final CPU-plus-RAM-join source had a 30-second diagnostic run. Do not describe that diagnostic as a 300-second timeout or a completed disassembly.

### Completed stage: uncertain entry order

The stage puts current guessed roots and calls deferred from primary code in one initial batch, in address order. Calls found while decoding this batch wait in the later inferred queue. A guessed call must pass flow validation before it creates a label. Primary code, hints, and retained known code keep their earlier priority.

`internal/disasm/fallback_order_test.go` covers three ordering constraints. The first test fails on the original source because a later guessed operand takes priority over an earlier deferred function. The second test exposed a defect in the first implementation: calls found in guessed code could interrupt the remaining initial paths. The third test checks operand ownership between guessed paths in one batch. All three pass after the queue and label fixes.

The Incident now decodes sampled starts `$01208B@$A08B` and `$012097@$A097`. It also keeps the full `JMP $A13C` at `$A094`. The earlier output decoded the branch operand `$A08C` as `ASL` and the jump operand `$A096` as `LDA ($60,X)`. The new output has no sampled misses or operand conflicts for this saved sample.

The final Incident output adds 109 warnings and removes 132 warnings, all outside the sample. It changes 258 old unobserved decoded starts to another output form and adds 194 starts. Both old and new program dumps contain repeated `$30` branch chains near physical `$019CD9`. Entry order changes their alignment and reach. These remain uncertain speculative regions. Do not treat the two sampled gains as proof that all output changes improve quality.

The queue change also exposed unproved paths into erased ROM tails. In Spook-o'-tron, an intermediate candidate added 5,588 unofficial starts on `$FF` bytes. The current architecture check stops unproved speculative continuation into a uniform erased tail. It uses the existing minimum length of 256 bytes. It permits primary flow, explicit code hints, recorded execution, known explored starts, and mixed unofficial code. `TestSpeculativeContinuationRequiresEvidenceForErasedTail` covers these cases. Its guessed-path case failed before this check.

The current Spook pilot has 40,440 warnings, compared with 45,886 at `0b935e4` and 51,443 in the intermediate batch candidate. The observed warning count stays at two. A lower warning count alone does not prove that all removed output was wrong.

### Validation at this handoff

| Source or check | Result | Evidence under `resume-20261028/` |
|---|---|---|
| Intermediate queue candidate against fresh `0b935e4` | 45 ROMs completed exact reassembly; 63 reports had no new strict regression; 13 reports need output review | `fallback-paired-corpus-results.json`, `fallback-paired-corpus-completed-comparison.jsonl` |
| Cosmic in that run | Both fresh HEAD and candidate reached the 300-second limit; no complete report | Per-case logs and `fallback-paired-corpus-results.json` |
| Current erased-tail candidate | Seven ROMs completed exact reassembly; nine reports had no new strict regression against fresh HEAD; four reports need output review | `fallback-tail-results.json`, `fallback-tail-head-completed-comparison.jsonl` |
| Current aggregate gate | `GOBIN=... GOWORK=off make lint test` passed, including both linters and race tests | `gate-tail.log` |
| Current source identity | All 459 source, module, and configuration hashes matched at handoff | `fallback-tail-source-manifest.json` |
| Final candidate corpus | 45 ROMs completed exact reassembly; all 63 reports had no new strict regression against fresh HEAD; 14 reports changed unsampled output | `fallback-tail-final-head-comparison.jsonl`, `fallback-tail-final-output-review.json` |
| Final Cosmic run | Reached the 300-second limit, as fresh HEAD did; no complete report | `m071-3-fallback-tail-rest-result.json` |
| Accepted-baseline comparison | Eight reports still regress against `319b2b0`; these losses or conflicts also exist at fresh HEAD | `fallback-tail-final-accepted-comparison.jsonl` |
| Final formatting | `GOWORK=off go fmt ./...` passed; only a function comment moved after the passing gate | `fallback-commit-source-manifest.json` |

The final review records all 14 changed reports. Observed warnings do not change. Most large removals are raw `$FF` starts: all 5,437 removed Spook raw starts are `$FF`. Twenty-five new Spook raw starts are also `$FF`; the continuation guard does not reject every direct speculative branch. The other changes include cold entry alignment and labels. These limits remain relevant to later code discovery work. See `fallback-tail-review-notes.json` and `fallback-tail-final-output-review.json`.

The source, paired reports, program dumps, runners, and logs are under `/tmp/retrodisasm-check/resume-20261028/`. The transfer snapshot preserves the files that existed when it was made. The later final results use the `fallback-tail-final-*` prefix and must be transferred separately. Keep both fresh HEAD and accepted-baseline comparisons. Do not overwrite the older reports.

### Completed stage: RAM record inputs

Source base: `2824580`. The change keeps input combinations of record decoders. The analysis must observe indirect reads from mapped PRG and indirect writes to RAM before a call or backward branch. Other functions keep their normal RAM input limits. A bank-write port can still supply mapped ROM on a read; use the PRG mapping as evidence.

The loop analysis also keeps known RAM values separate when A, X, or Y loads the value before its comparison. It accepts zero page, internal RAM, and cartridge RAM. A record call can update that value. Ordinary memory writes still use the existing loop rules.

The ROM-independent regression checks returned RAM bytes, not only discovered entries. An entry mark can survive after the caller's pointer value is lost. The regression failed on `2824580` and passes with the new code. It now covers 27 counter variants. Nine prefix cases cover accepted decoders and rejected calls, loops, RAM copies, and direct stores. `gate-ready.log` records the passing full lint and race-test gate.

The production run gained 50 sampled physical and CPU starts in both saved Dizzy samples, with no loss or new conflict against `2824580`. It reaches the real `$F504 -> $87E4` call. Against `319b2b0`, it still loses 52 starts and gains 44. Do not describe the net gain as recovery of all 58 earlier losses.

| Dizzy, fixed 600-frame sample | Before `2824580` | After |
|---|---:|---:|
| Decoded physical and CPU starts | 4,268 | 4,318 |
| Missing starts | 119 | 69 |
| Operand conflicts | 0 | 0 |
| Warnings | 10 | 10 |

The isolated narrow prototype took 92.16 seconds and peaked at 1,475,372 KiB RSS. The production corpus run used two native workers; its Dizzy job took 118.54 seconds. The two sources and run conditions differ. These timings are not a controlled speed comparison against `2824580`.

The broader prototype applied the input rule throughout each function. It gained 81 starts but lost 333, took 111.16 seconds, and peaked at 3,186,336 KiB RSS. It was rejected. A RAM-counter change alone also failed to preserve the initializer's script pointer. Do not repeat either experiment as a proved fix.

The final production run accounts for all 46 ROMs: 45 reassembled exactly, and all 63 completed reports have no new sampled loss or conflict against `2824580`. Cosmic alone reached the 300-second limit, as before. The full lint and race-test gate passed on the same source. Eight reports still regress against `319b2b0`.

Only Dizzy's two reports and Metroid changed unsampled output. Dizzy removes 60 unsampled decoded starts and adds 218; its warnings stay equal. Metroid adds five warnings and removes two, all outside the sample. Four cold raw starts are new. No observed warning changes. Keep these uncertain boundaries as a limit of this stage, not as proved improvements. `dizzy-output-review.json` and `metroid-output-review.json` retain the locations.

Evidence and tools are under `/tmp/retrodisasm-check/initializer-20261028/`. `record-corpus-results.json` records every exit. `record-completed-head-comparison.jsonl` and `record-completed-accepted-comparison.jsonl` record the two comparisons. `gate-ready.log` records the passing gate. Earlier diagnostic sources are under `descriptor-20261028/`. Neither directory is in the fixed transfer archive.

### Completed stage: stream dispatch loops

Source base: `e00d882`. The focused Dizzy case first loses the cursor at `$F491`. The same loop path joins `$9FDE` with `$9FE3`; RAM-input widening did not change the cursor in that case. The case runs in 0.06 seconds on the source base. A private prefix prototype reaches `$B88B` and `$8966`, but expands the case from 6,624 to 566,666 states. This is diagnostic evidence, not a whole-ROM performance result.

The new code keeps known ROM cursor positions separate on backward transfers. A bounded prefix must read mapped PRG and reach a known indirect jump. It follows known forward branches and bank writes. Calls, unknown branches, taken backward branches, unofficial instructions, and direct jumps reject an unclassified prefix. The classification belongs to the target context and physical code location. Once classified, its final zero record must also keep its own position. Requiring another indirect jump on that final record merged it with the preceding record and lost handler results.

Eight generic loop variants check the returned handler results. They cover both indirect addressing modes and a page crossing. They fail with the `e00d882` loop code and pass with the change. Nine prefix cases check admission and rejection, including a bank write before the ROM read. `dispatch-20261028/gate-commit.log` records the passing final lint and race-test gate.

The production Dizzy job reassembles exactly. Both saved samples gain 68 physical and CPU starts against `e00d882`, with no loss or new conflict. They recover all 52 starts still lost against `319b2b0` and gain 60 starts beyond that baseline. Warnings stay at 10. Unsampled decoded starts gain 210, with no removal; these starts have no sample confirmation.

Kirby's saved samples gain 18 and 22 starts against `e00d882`, with no loss or new conflict. Its observed warnings stay equal. Unsampled decoded starts remove 81 and add 59 or 55, depending on the sample. Unsampled raw starts remove 21 and add two. Warnings remove 25 and add four, all outside the sample. These boundary changes remain uncertain. `kirby-output-review.json` records the locations and ROM bytes.

| Dizzy, fixed 600-frame sample | Before `e00d882` | After |
|---|---:|---:|
| Decoded physical and CPU starts | 4,318 | 4,386 |
| Missing starts | 69 | 1 |
| Operand conflicts | 0 | 0 |
| Warnings | 10 | 10 |

The remaining sampled start is physical `$000C7D`, CPU `$8C7D`. Its bytes start `4C B8 EF` (`JMP $EFB8`). The output classifies its first two bytes as a table word. Keep that table-boundary failure separate from the recovered cursor path.

All 46 production jobs are terminal: 45 exact reassemblies and Cosmic's existing 300-second timeout. All 63 completed reports have no new sampled loss or conflict against `e00d882`. Only the four Dizzy and Kirby reports change output. Six reports still regress against `319b2b0`: Kirby 600, Ultimate Stuntman, Project Blue, Swords and Runes, Quattro Arcade, and Quattro Sports. The runner exits with an assertion failure because it requires all 46 jobs to exit zero; the saved per-case results identify Cosmic as the only failed job.

Evidence, source hashes, prefix prototypes, runners, and results are under `/tmp/retrodisasm-check/dispatch-20261028/`. `corpus-command.json` records the run. `stream-corpus-results.json` records all exits. `stream-completed-head-comparison.jsonl` and `stream-completed-accepted-comparison.jsonl` record the two comparisons. `stream-completed-output-review.json` records output changes. These files are outside the fixed transfer archive. Keep them and the required helper sources for the next phase; compiled prototypes can be rebuilt.

### Completed stage: resolved indirect targets at table boundaries

Source base: `4a74d2f`. Runtime returns from the script dispatcher at `$F4B7`, then executes `JMP ($C3)` at `$EFB5` and reaches `$8C7D` in bank 0. Static analysis also retains `$C3/$C4 = $8C7D` and decodes that target in the correct bank. Its source path is speculative. Heuristic table growth from `$8C3D` claims a 33rd word at `$8C7D` before the deferred code entry is parsed. This is an output ownership failure.

The change records targets of resolved indirect jumps when their physical bank is known without a guess. It keeps this evidence in each bank view and across analysis rounds. The source path keeps its speculative status. Pointer-table growth checks both bytes for this evidence before it claims a word. A guessed destination bank does not supply the evidence. The numeric `LocationKind` values stay unchanged.

The ROM-independent regression fails with the old table guard and passes with the change. Its variants check a speculative source, a known source, and JMP-shaped bytes without callback evidence. The known-source control calls its callback before the uncertain dispatcher; a direct exploration check confirms the target in `KnownCode`. The old table guard still fails this case because table growth runs before that entry is parsed. Mapper tests check unchanged mapping and confidence, and reject guessed target banks. Jump-engine tests check both bytes of a word and an unmarked control case. `gate-commit.log` records the passing final lint and race-test gate.

Both Dizzy reports decode all 4,387 sampled starts. Each gains one start against `4a74d2f`, with no loss or new conflict. The fixed 1,200-frame Quattro Sports sample gains seven starts; all seven recover older losses against `319b2b0`. Sports now loses 84 starts against that baseline, with its five older new conflicts unchanged.

| Saved sample | Decoded before | Decoded after | Missing before | Missing after | Conflicts before / after |
|---|---:|---:|---:|---:|---:|
| Dizzy, 600 frames | 4,386 | 4,387 | 1 | 0 | 0 / 0 |
| Quattro Sports, 1,200 frames | 11,500 | 11,507 | 113 | 106 | 9 / 9 |

The full run accounts for all 46 ROMs: 45 exact reassemblies and Cosmic's existing 300-second timeout. All 63 completed reports have no new sampled loss or conflict against `4a74d2f`. Six reports still regress against `319b2b0`. The runner exits with an assertion failure only because Cosmic does not exit zero. `boundary-corpus-results.json` records all exits. The two `boundary-completed-*-comparison.jsonl` files record the comparisons.

Only Dizzy's two reports and Sports change output. Dizzy removes the false `$B84C` entry formed by the word `4C B8`; this removes two unsampled decoded starts, three unsampled raw starts, and four warnings. Its warnings drop from 10 to six, with no new warning. Sports adds 17 unsampled starts in the recovered `$A9FD-$AA37` function region. It removes no decoded start or warning and adds no warning. Observed warnings stay equal in both ROMs. Keep the unsampled Sports paths as a limit of the sample. `dizzy-output-review.json`, `sports-output-review.json`, and `boundary-completed-output-review.json` retain the details.

Evidence and runners are under `/tmp/retrodisasm-check/table-boundary-20261028/`. `static.log` records the known continuation pointer, target, and table claim. `native-per-recorder.log` records two runtime paths. Emulator scripts run in parallel; keep diagnostic state in each recorder and identify the recorder in each line. A shared ring mixed runs during the first diagnostic. The valid diagnostic sample matches the saved frames, opcodes, operands, and opcode views, but adds operand views. Keep the original fixed samples for comparison. Keep the reports, manifests, gate logs, and valid helper sources for the next phase. These files are outside the fixed archive; compiled diagnostic binaries can be rebuilt.

## 6. Verified technical findings

### RAM and CPU values

RAM tracking already extends beyond zero page. It includes internal CPU RAM and cartridge RAM through the mapper RAM model. Do not implement a second zero-page-only tracker. Canonicalize RAM mirrors and account for readable, writable, unknown, and mapper-controlled RAM modes.

Keep value bits and known-bit masks. An uncertain indexed store must invalidate only addresses that the index can reach. Zero-page wrap, partial bounds, stack addresses, and cartridge RAM modes matter. Do not clear the hardware stack model when the possible writes exclude it.

Demand inputs when a function needs them for an address, branch, mapper write, or returned value. Requesting every RAM read eagerly caused too many function variants. Deferring copied bytes as entry references helps preserve information without immediate specialization. A later scalar use must still request the value.

Unary addition, shifts, and bit extraction can remain symbolic across calls. Returned carry must resolve against the caller too. Mixed expressions that cannot be represented must retain a dependency, rather than invent a concrete value or erase the source.

Function input requirements are bank-sensitive. New requirements make old summaries obsolete. Retire their published code evidence with care: a queued location, an entry marker, and an actually decoded instruction are different facts.

CPU input specialization keeps the first eight combinations. Later combinations now keep the monotonic join of common known bits. RAM variants use the same common-bit principle. The joined state can lose known bits; it must not regain bits that some observed input contradicted.

Bee 52 demonstrated the need for both joins. Losing the common `X=0..3` bound made `STA $9F,X` appear able to wrap into pointer bytes `$79/$7A`. CPU joins alone recovered one of 57 lost starts. CPU and RAM joins recovered all 57, with no new conflicts. Linus also recovered its nine earlier losses.

### Entries, table dispatch, calls, and output

Deathbots lost 528 sampled starts when a known RAM dispatch index hid other valid table entries. The fix marks the other plausible table targets as speculative entries. It does not execute the unused table edges with the current CPU/RAM state. The final pilots recover those losses and gain 191 CPU starts over `319b2b0`.

`View.EntryOnly` separates entry boundaries from completed flow analysis. Previously, every marker entered `view.Code`; the parser then treated an unexecuted jump as explored and refused its missing target. Keep this distinction through view merging and evidence lookup.

Known-false forward branches can retain plausible static target entries without executing their bank effects. This behavior is in `banking_untaken_branch.go`. Extending it to other edges requires separate evidence and conflict checks.

Give explicit and primary code its intended priority over speculative operand seeds. Find jump tables before module exports. Preserve inline parameters after return-address readers. A direct call after a bank-changing helper does not prove code in the old bank.

Reject inferred control transfers into I/O, while keeping explicit hints and execution evidence. Use the encoded relative distance when a rejected or protected branch target has no label, so relocatable output still reassembles.

Alias output must decode called entries again at the selected output origin. Copying only entry addresses avoids copying assembly text with the wrong CPU origin. Existing operands, data, pointer records, and explicit annotations keep their priority.

Quattro executes copied RAM trampolines. One path is `C071 -> RAM $0600`, with `LDA #$18; STA $9000; JMP $FB50`. Another path from `$FB99` branches in RAM, calls PRG at `$AEA9`, writes `$9000`, and jumps to `$C004`. Skipping the PRG call or assuming its effects loses the correct return state.

### Performance

Immutable RAM joins can reuse an input block, page, or outer-page handle when the result equals that input. This avoids allocation and scanning without changing the abstract values. The subset-join benchmark at `319b2b0` improved by about 5.86 to 6.08 times; different-result and equal joins stayed comparable. All 64 complete Coverage objects stayed equal. Do not generalize this microbenchmark into a whole-ROM speed claim.

The broad RAM analysis still has state growth. A 30-second final-source Cosmic diagnostic recorded 358,489 seen states, 11,084 contexts, and 8,269,504 processed operations; `limited=false`. Function `$D695` had 1,581 contexts with only one active. These are bounded diagnostics, not final totals.

The old hot-state trace showed known RAM bits disappearing one address at a time at `$03BA`, `$03B9`, `$049B`, `$043B`, and `$03BC`, with `Y=31`. No stale queued executions were observed at the selected states. The hot loop was physical bank 0 around `$8688`, not a call in bank 12. Always resolve the physical bank before interpreting a CPU address.

The final profile includes hashing, `instructionValueInputs`, `apply`, `enqueueResolved`, `finishCopyLoop`, and RAM joins. A private root-jump-flow change did not materially reduce the state count. Do not apply it as a proven optimization. Batching dependency requests is a possible next experiment, not an implemented fix.

The new entry queue initially rebuilt `protectParsedOperands` for each guessed root. A controlled NEScape profile attributed 74.28% of cumulative CPU time to that operation. The fix takes one snapshot for the initial batch. Dynamic operand-owner checks protect instructions found later in the same batch.

One isolated run changed from 39.35 seconds to 13.20 seconds. Cumulative Go allocation changed from 9,923,481,688 to 3,483,865,904 bytes. The complete Coverage objects were equal. See `profile-before-nescape-result.json`, `profile-after-nescape-result.json`, their logs, reports, and CPU profiles. These measurements compare two intermediate sources. They show removal of an introduced slowdown. They are not a speed claim against HEAD or a measurement of the later erased-tail candidate.

## 7. Remaining failures and diagnostic entry points

| Case | Evidence to start from |
|---|---|
| Dizzy | The table-boundary stage decodes all 4,387 sampled starts with no conflict. The current fixed samples have no missing start. New gameplay samples can test later paths. |
| Kirby 600 | Lost starts: `$07B452@$B452` (`AND #$18`), `$07B454@$B454` and `$07B455@$B455` (`LSR`). New conflicts: `$068C80@$AC80`, `$06CC81@$AC81`. |
| The Incident | The completed queue stage recovers `RTS` at `$012097@$A097` and the branch at `$01208B@$A08B`. The older false owner at `$012096@$A096` decoded `A1 60` within the true `JMP $A13C` at `$012094`. Unobserved data regions remain uncertain, as section 5 records. |
| Swords and Runes | Lost `RTS` at `$068286@$8286`. New conflict `$06004D@$804D`. Nearby bytes: `8D 07 20 A9 00 8D 07 20 60 A9 00 8D 07 20 A9 D6`. |
| `m071-11` | The full comparison found 136 lost starts against `319b2b0`, with no new conflicts. These losses also exist at fresh `0b935e4`. Trace the first lost producer; the earlier checkpoint pilots did not cover this case. |
| `m111-5` | The full comparison found 24 lost starts against `319b2b0`, with no new conflicts. These losses also exist at fresh `0b935e4`. The producer is not yet diagnosed. |
| Arcade | New conflict `$02E37B@$E37B` is the `$85` operand of the true `JMP $E385` at `$E37A`. |
| Sports | Seven starts in the `$03A9FD-$03AA37` function are recovered. Eighty-four older losses remain, starting at `$03B86B@$B86B`. New conflicts remain at `$03CAF9@$CAF9`, `$03CB44@$CB44`, `$03EB53@$EB53`, `$03EB55@$EB55`, and `$03EB56@$EB56`. |

The Swords diagnostic also lacks the sampled prefix at physical `$06827C`, `$06827E`, `$068281`, `$068283`, `$068286`, and `$068287`; `$068289` is decoded. The one-start loss against the older baseline does not describe the complete missing path. Its producer remains unverified.

For Dizzy, the old `319b2b0` diagnostic first marks `$87E4` through `mark <- markFlow <- guess <- resolveBanks <- resolve <- step <- explore`. A new stack trace on 2026-10-28 identifies the producer: `enqueueFrom` at bank 11 `$87E1`, then `enqueue`, state widening, and `enqueueResolved`. Widening loses the mapped bank and permits a bank-0 guess. No parser exploration entry for `$87E4` was recorded. The earlier claim that a parser hint supplied this entry was incorrect. The preceding bank-0 instruction at `$87E1` is `JMP $879B`.

The runtime trace identifies the real call: physical `$03F504`, CPU `$F504`, contains `JSR $87E4`. Its handler starts at fixed-bank `$F4E1`. The dispatcher at `$F4AC` loads the handler address through a script cursor in `$CB/$CC`. The initial cursor is `$9FDC`, copied from `$C9/$CA`. Script bytes for this path are in PRG bank 1 at physical `$005FDC`. Neither `319b2b0` nor `2824580` decodes `$F4E1` or `$F504`. The record-input stage recovers them. Do not restore an accidental cross-bank guess as a substitute for a real path.

At `2824580`, the static diagnostic reaches `$F482` and `$F4AC` with unknown `$C9/$CA`, `$CB/$CC`, and target bytes `$1C/$1D`. Later traces prove that the descriptor reads at `$C5A4/$C5A9` are correct. Function `$C500` returns `$9FDC` to `$84EF`. The call at `$8503` to `$888D` then loses that pointer. An unknown indirect store at `$892B` can clear all tracked RAM. Keeping the record inputs and loop values separate recovers the real call path. The next failure is later in the script dispatch, not the descriptor read.

Evidence from the resumed investigation is in `/tmp/retrodisasm-check/resume-20261028/`: `old-stack-dizzy.log`, `native-dispatch-dizzy.log`, `current-stream-dizzy.log`, and `dizzy-pairs.json`. The fresh comparison of `0b935e4` against `319b2b0` still loses 58 starts and adds no conflicts. The diagnostic runtime sample has the same opcodes, operands, and opcode CPU views as the fixed 600-frame sample. It also records operand CPU views that the older sample omits. Keep the original sample for comparison; these two sample objects are not interchangeable.

Other hypotheses remain unverified: marking nonexecuted fall-through entries, scanning conditional bank helpers more precisely, batching function dependency requests, and broader interrupt RAM effects. Keep them separate from verified causes. Earlier eager-RAM, broad confidence, return-stop, and origin experiments could pass unit tests and exact reassembly while failing strict ROM comparisons. Inspect the archived history before repeating those experiments.

Specific failed experiments also remain useful:

- `activeBankHelperValues` simulated short helper-register effects. Unit tests and the full gate passed, but the nine-ROM comparison lost code in Kirby, Incident, NEScape, and Swords. It was not accepted.
- `activeCallFlowTargets` passed an initial four-ROM comparison, but Double Dragon lost 82 starts. Module-export queue order needed separate treatment. Do not copy the initial experiment as a complete fix.
- `entry-flow-bank-widen` changed speculative root bank selection. It lost 417 NEScape starts and introduced Kirby losses and conflicts. Do not restore broad bank guesses to recover one entry.
- The first fallback queue sorted calls found in guessed code with the initial paths. A small regression test proved that this lets a guessed call take an instruction operand. Keep the two queue generations separate.
- Validation of unmapped entries must occur before ordinary address rejection records the final result. Keep the unmapped exploration feedback. Check address validity before flow logic that needs a non-nil offset.

## 8. Reproduce a saved comparison

The historical archive has two source tools under `artifacts/`. In the example below, set `HANDOFF` to the extracted `retrodisasm-resume-59827e1` directory:

- `probe-multiple-samples.go`: samples a ROM, or runs exact static disassembly once and measures one or two saved samples.
- `quality-origin-evidence.go`: calls `quality.Compare` for every report pair. Exit 1 means at least one measured regression. A missing report or incompatible sample is an error, not a regression result.

Build through Go overlays that replace the checkout's `main.go`. This keeps the tool in the module's `internal` import scope. Directly running the copied Go file from outside the module can fail the internal-package import rule.

Export `REPO` as the new checkout path, `HANDOFF` as the extracted archive directory, and `CHECK` as a new scratch directory. Use absolute paths. Create the directory first.

```sh
mkdir -p "$CHECK"
python3 - <<'PY'
import json, os, pathlib
repo = pathlib.Path(os.environ['REPO']).resolve()
handoff = pathlib.Path(os.environ['HANDOFF']).resolve()
check = pathlib.Path(os.environ['CHECK']).resolve()
for name, source in [('measure', 'probe-multiple-samples.go'),
                     ('compare', 'quality-origin-evidence.go')]:
    overlay = {'Replace': {str(repo / 'main.go'): str(handoff / 'artifacts' / source)}}
    (check / (name + '-overlay.json')).write_text(json.dumps(overlay))
mod = (repo / 'go.mod').read_text()
mod += '\nreplace github.com/retroenv/nesgoemu => ' + json.dumps(str(handoff / 'quattro-emulator-source')) + '\n'
(check / 'probe.mod').write_text(mod)
(check / 'probe.sum').write_bytes((repo / 'go.sum').read_bytes())
PY
```

Run these builds from `$REPO`, after all previous jobs finish:

```sh
GOWORK=off go build -modfile="$CHECK/probe.mod" -overlay="$CHECK/measure-overlay.json" -o "$CHECK/measure" .
GOWORK=off go build -modfile="$CHECK/probe.mod" -overlay="$CHECK/compare-overlay.json" -o "$CHECK/compare" .
```

Extract `Sample` from a saved baseline report and save it as gzip JSON. Use that exact sample for both sources. `cases.json` identifies reports and ROMs. Example with exported `BEFORE`, `SAMPLE`, `AFTER`, and `ROM` paths:

```sh
python3 - <<'PY'
import gzip, json, os
with gzip.open(os.environ['BEFORE'], 'rt') as src:
    sample = json.load(src)['Sample']
with gzip.open(os.environ['SAMPLE'], 'wt') as dst:
    json.dump(sample, dst)
PY
timeout 300 "$CHECK/measure" measure "$ROM" "$SAMPLE" "$AFTER" 0
```

The adapter accepts a second sample and report after `0`. This measures the same static output against both samples. Its own context timeout is 30 minutes; the outer 300-second limit was used for pilots. Exit 124 from `timeout` gives no complete report. Do not compare a missing or partial file.

Write a JSON list such as `[{"Before":"/absolute/baseline.json.gz","After":"/absolute/current.json.gz"}]`, then run:

```sh
"$CHECK/compare" "$CHECK/pairs.json"
```

For new changes, compare against the 63 `boundary-corpus` reports and the accepted `319b2b0` baseline. Keep the earlier `stream-corpus`, `record-corpus`, `2824580`, and `0b935e4` reports for feature comparisons. Use `59827e1` reports when investigating that checkpoint. A result can preserve the current HEAD but still retain its known regressions. Keep old reports immutable. If measurement rules change, regenerate both reports with the new rules and the same sample.

For new samples, the adapter command is `measure sample ROM SAMPLE FRAMES`. Keep the recorded frames, all opcode and operand locations, CPU views, and emulator source identity. New input scripts or frames can expose new code; they also change the sample and invalidate a direct comparison with the old one.

## 9. Development and measurement workflow

1. Select one failing location or one measured performance problem. Record the exact source, dependency, ROM checksum, sample, command, timeout, and expected result.
2. Inspect physical bytes, CPU mapping, and the instruction owner. Add diagnostics in a private source copy or overlay. Keep temporary logging out of production source.
3. Prove the cause with a small behavior test that fails before the fix. Cover the relevant mapper state, bank, RAM source, and rejection case. Avoid a test that only repeats the implementation.
4. Make one coherent fix. Preserve unknown values and source dependencies. Do not use arbitrary instruction or memory limits to hide a state-growth defect.
5. Format with `GOWORK=off go fmt ./...`. Run explicit focused packages, for example `GOWORK=off go test -count=1 -timeout=180s ./internal/arch/m6502 ./internal/disasm ./internal/pipeline`.
6. Build the native pilot adapter. Finish all build, test, lint, and profile jobs before timing. Use the same dependency and saved samples. The old correctness pilots used at most two native workers. Use one worker for a controlled performance comparison; report changed hardware and worker settings.
7. Check exact reassembly, strict comparison, warnings, unobserved code, and origins. Run the affected pilot cases first. Run the full 46-ROM/64-report corpus before declaring the quality phase complete.
8. Run `GOBIN="$CHECK/gate-bin" GOWORK=off make lint test` once when the coherent source change is ready. It runs both linters, installs into scratch, then runs race tests. Preserve the log and terminal exit code. A private candidate gate applies to the actual source only when all relevant hashes match.
9. Review the full working diff. Stage and commit only with user authorization. Inspect the full staged diff and verify the intended files. Preserve unrelated work. Use a concise lowercase package-prefixed subject and no attribution footer. Never push or commit dependency repositories without a separate request.
10. Update this plan with outcome, evidence, limits, and the next target. Keep required reports, samples, profiles, helper sources, and manifests in a durable transfer location. Remove obsolete scratch outputs only after checking that no job or next phase needs them.

Read and edit bounded file sections. Check each command result before dependent work. If a diagnostic result is truncated, read the missing part. In scripts, replace a function by its boundaries and review the resulting diff; broad text replacements previously changed the wrong block.

Report progress by acceptance conditions: reproduction, failing test, fix, focused checks, ROM pilots, full gate, corpus, and commit. Do not invent a phase percentage from elapsed time or source file count. Coverage percentage and work completion percentage are different measurements.

## 10. Next targets on the new PC

0. **Entry-order, record-input, stream-loop, and table-boundary stages completed.** Each final run has 45 exact ROMs and 63 reports without a new sampled regression against its preceding checkpoint. Cosmic remains incomplete. All full gates pass. Section 5 records output review and limits. Start from the latest source; do not repeat a stage from the older transfer document.

1. **Dizzy's fixed-sample recovery is complete.** The record-input, stream-loop, and table-boundary stages recover every missing start in both saved 600-frame samples. Later gameplay is unmeasured. Continue with target 2 and retain all these starts.
2. **Preserve instruction owners and missing inputs.** Diagnose Swords, Kirby, Arcade, Sports, `m071-11`, and `m111-5` individually. Use the exact conflict addresses and reports in section 7. Keep entry strength, decoded flow evidence, branch paths, and bank-helper effects separate. Do not assume all failures share one cause.
3. **Bound Cosmic work through a measured algorithm change.** Rebuild the archived census against the checkpoint. Compare fixed-duration state counts and a complete native run. The 30-second profile alone cannot establish completion or whole-ROM speed.
4. **Run the complete acceptance corpus.** All 46 ROMs must reassemble exactly. All 64 strict comparisons must pass against the accepted baseline, with review of unsampled output changes. Run the full lint/test gate on the exact final source. Commit the finished phase when authorized.
5. **Improve remaining mapper coverage.** Mapper 232 has the largest measured gap. GTROM callback/script initialization and low-coverage mapper 79 games also remain useful targets. Trace descriptor and script inputs before callback initializers; a prior alias-store-only experiment left all 116 observed initializer inputs unknown and changed no report.
6. **Update the emulator pin separately when suitable.** Verify published mapper 232 support, sample behavior, dependency tests, and checksum effects. Do not make the historical baseline depend on a moving local checkout.

Targets 1 and 2 share evidence rules. Target 3 can be investigated separately with the same source. Avoid combining several speculative mechanisms into one large unmeasured patch. A checkpoint commit is allowed when explicitly requested, but must identify remaining regressions as `59827e1` does.

## 11. Archive index and limits

### Current archive: `retrodisasm-resume-20261028.tar.gz`

| Archive path | Use |
|---|---|
| `HANDOFF.md` | This document at transfer time |
| `retrodisasm.bundle` | Branch and reachable Git history through `0b935e4` |
| `worktree.patch` | All tracked working changes, including the revised handoff document |
| `untracked/internal/...` | Three new Go files from section 12 |
| `working-files-sha256.json` | Hashes for all ten working files after patch and file restoration |
| `current-cases.json` | Portable 64-report index with ROM paths and available reports from each source |
| `evidence/resume-20261028/` | Native reports, samples, comparisons, diagnostic sources, manifests, gate logs, and profiles from the resumed investigation |
| `tools/` | Current copies of the native measurement and strict comparison helper sources |
| `previous-handoff.tar.gz` | The unchanged historical `59827e1` archive described below |
| `files-sha256.json` | Checksums of archive files, excluding this checksum list itself |

The archive excludes native binaries and scratch install directories. Rebuild the tools on the new PC. A runner's path to a binary describes an old job; it does not guarantee that binary is in the archive. Private diagnostic source copies preserve evidence. Do not apply them to production source as patches.

### Historical nested archive: `retrodisasm-resume-59827e1.tar.gz`

| Archive path | Use |
|---|---|
| `HANDOFF.md` | This plan |
| `retrodisasm.bundle` | Source and reachable Git history through `59827e1` |
| `cases.json` | Portable 64-report corpus index, ROM paths, checksums, sample frames, and current pilot matches |
| `artifacts/committed-quality-status-319b2b0.json` | Last full corpus status, including per-game counts |
| `artifacts/*ram-join-subset-phase-corpus-*.json.gz` | The 64 accepted baseline reports, with fixed samples |
| `artifacts/*complete-entry-flow-ram-join-pilots*` | Bee 52, Dizzy, Deathbots final pilot evidence |
| `artifacts/*complete-entry-flow-remaining-regressions*` | Kirby, Linus, Incident, Swords, Arcade, Sports final pilot evidence |
| `artifacts/commit-checkpoint-*` | Final source hashes, full diffs, commit text, and gate log |
| `artifacts/latest-state.json`, `artifacts/current-goal-progress.json` | Detailed history, failed experiments, and prior evidence paths |
| `artifacts/*cosmic*`, `artifacts/*dizzy*` | Selected profiles, logs, and diagnostic tools |
| `diagnostics/` | Frozen source copies for Cosmic and old/new Dizzy diagnostics; not patches to apply |
| `quattro-emulator-source/` | Frozen emulator source used for mapper 232 measurements |
| `files-sha256.json` | Checksums of archive files, excluding this checksum list itself |

The archive keeps selected evidence, not every old scratch binary or experiment source. The raw history can refer to excluded paths. Reconstruct committed source from Git. Treat excluded private experiments as historical notes, not reproducible current candidates. The archive excludes the ROM corpus and wiki; transfer those separately if needed. No dependency changes were staged or committed during this handoff.

## 12. Files in the entry-order stage

Commit `2824580` includes all ten files below. At transfer time, seven files were modified and three Go files were untracked. The archive stores those seven files in its patch and the three files under `untracked/`. A branch bundle that ends at `0b935e4` needs both parts.

| Status at transfer | File | Role |
|---|---|---|
| Modified | `internal/disasm/banks.go` | Build and run the initial fallback batch; take one initial operand snapshot; share seed queue logic |
| Modified | `internal/disasm/disasm.go` | Store the initial fallback queue separately from later inferred calls |
| Modified | `internal/disasm/parser.go` | Sort initial entries, drain both generations, and keep existing operand owners |
| Modified | `internal/disasm/parser_entries.go` | Validate guessed calls before label changes; call the optional speculative continuation check |
| Untracked | `internal/disasm/fallback_order_test.go` | Three regression tests for deferred calls, later calls, and same-batch operand ownership |
| Modified | `internal/arch/m6502/inferred_fill.go` | Share the erased-byte constant with the existing erased-tail test |
| Modified | `internal/arch/m6502/callback.go` | Use that shared constant in the existing callback check |
| Untracked | `internal/arch/m6502/inferred_continuation.go` | Stop unproved speculative paths before erased tails; retain explicit and recorded evidence |
| Untracked | `internal/disasm/erased_tail_test.go` | Test guessed, primary, hinted, executed, explored, and mixed unofficial paths |
| Modified | `docs/bank-quality-resume.md` | Preserve this status, workflow, findings, and transfer instructions |

The queue, its performance correction, the tail guard, and the tests form one stage. The guard corrects output noise exposed by the queue change. Splitting these files into independent commits needs separate validation. The `setOffsetContext` comment is now directly before that function.

The passing gate can be reused while executable Go source, dependencies, configuration, and test inputs stay unchanged. The later source correction only moved a comment. Final formatting and source-hash checks passed. A new source fix or a different dependency requires checks for the behavior it can affect.

The user previously requested commits for finished stages in this repository and no pushes. Dependency repositories must not be committed. Respect the latest user instruction when work resumes. Do not infer a finished phase, an approval, or a new work request from this document alone.

## 13. Files in the RAM record-input stage

| File | Role |
|---|---|
| `internal/arch/m6502/banking.go` | Keep decoder evidence by function and context; observe accesses before each instruction |
| `internal/arch/m6502/banking_ram_record.go` | Recognize the decoder prefix and retain its correlated RAM inputs |
| `internal/arch/m6502/banking_ram_inputs.go` | Apply that decision before the ordinary RAM variant join |
| `internal/arch/m6502/banking_precise_loop.go` | Keep compared RAM values separate across record calls, for A, X, and Y |
| `internal/arch/m6502/banking_data_reader_loop_test.go` | Check preserved caller RAM across record loops and RAM regions |
| `internal/arch/m6502/banking_ram_record_test.go` | Check prefix admission, rejected larger functions, and mapped ROM reads |
| `docs/bank-quality-resume.md` | Record results, limits, retained evidence, and the next target |

Keep the final reports, fixed samples, source manifest, and native helper sources for the next comparison. Keep the rejected prototype sources and result summaries to avoid repeating them. Compiled prototype binaries can be rebuilt and are not required.

## 14. Files in the stream-loop stage

| File | Role |
|---|---|
| `internal/arch/m6502/banking.go` | Keep the admitted prefix locations in each explorer |
| `internal/arch/m6502/banking_precise_loop.go` | Apply ROM cursor paths to stream dispatchers |
| `internal/arch/m6502/banking_stream_loop.go` | Check a bounded prefix and preserve final record positions |
| `internal/arch/m6502/banking_stream_loop_test.go` | Check returned handler results across loop variants |
| `internal/arch/m6502/banking_stream_prefix_test.go` | Check mapped reads, bank writes, and rejected prefixes |
| `docs/bank-quality-resume.md` | Record results, limits, and the next target |

## 15. Files in the table-boundary stage

| Files | Role |
|---|---|
| `internal/arch/m6502/banking.go`, `banking_indirect_targets.go` | Record resolved indirect targets without changing their source confidence |
| `internal/mapper/view.go`, `view_indirect_target_test.go` | Keep targets by physical bank and CPU origin; reject guessed destination banks |
| `internal/disasm/banks.go`, `banks_entries.go`, `disasm.go`, `indirect_targets.go` | Preserve evidence across rounds and expose it to table analysis |
| `internal/disasm/indirect_table_boundary_test.go` | Check code ownership and an unselected data control case |
| `internal/jumpengine/jumpengine.go`, `indirect_target_test.go` | Stop table growth before either byte of a resolved target |
| `docs/bank-quality-resume.md` | Record results, limits, and remaining validation |
