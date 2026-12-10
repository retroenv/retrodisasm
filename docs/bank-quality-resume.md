# Banked NES disassembly: resume plan

## 1. Read this first

Update 2026-12-10 (audit): The directory `quality-runs/` that section 5 names is not on this PC. A search for `quality-runs`, `results.tsv`, and `qualityprobe` in the home directory found no file. Thus the samples and the reports of the `fae968b` baseline and of the later stages are not available for a comparison. Before the next change to the analysis, make a new baseline with the procedure of section 5, and keep the samples. `main` now has a newer `retrogolib` pin (`955419e`) that changes the output. Do not compare a baseline made after the merge of `main` with the counts in this document. The branch gate at `82f23d8` passes: `go build`, `go vet`, `go test -race`, `golangci-lint` `v2.16.0`, and `retrogolint` `v1.0.13`. See [Audit findings](audit-findings.md) and section 10 of [the merge plan](work-branch-changes.md).

Update 2026-11-05: The evidence paths and archives in `/tmp` that this document names do not exist on this PC. Measurements now use the committed tool `internal/cmd/qualityprobe` and its corpus script. Section 5, "Fresh baseline", gives the procedure and the new results. The new samples come from the current `nesgoemu` pin. Thus their counts are different from the older counts in this document. Do not compare a new report with an older report. Section 10 gives the current queue.

Handoff date: 2026-10-29 UTC. Branch: `bank-views-emulation`. The interrupt-callback checkpoint gains 52 decoded CPU starts over `8917abb`: 41 in Swords and 11 in Double Dragon. All 45 completed ROMs reassemble exactly. All 63 completed reports preserve the preceding checkpoint's sampled results. Linus completes on a separate retry; Cosmic still times out. Kirby 600, Quattro Arcade, and Quattro Sports still regress against the accepted `319b2b0` baseline. The quality goal is incomplete.

The Kirby checkpoint records the investigation and pauses work at the user's request. Production source is equal to `4bbf279`. Both diagnostic reports equal that checkpoint's complete reports. The runtime diagnostic reproduces its complete saved 600-frame sample. No quality fix is included. Read the Kirby investigation in section 7 before changing input limits.

Current evidence is in `/tmp/retrodisasm-check/swords-active-20261029/`. `corrected-source-manifest.json` records 475 source inputs. `corrected-gate.log` passes `make lint test`, including race tests. The native measurements use this exact source. `final-corpus-validation-results.json`, the final report-pair files, and the comparison files combine the corrected full run with the Linus retry. Section 5 gives the output review and limits.

The preceding CPU bank-input stage is `8917abb`. Its evidence is in `swords-20261028/`. Its 45 completed ROMs reassemble exactly, and its 63 reports preserve `f94c108`, with 695 added decoded CPU starts across five ROMs. Its source manifest records 474 inputs. Keep this checkpoint for comparison; do not use its measurements to fill a missing current result.

Use the latest branch bundle and this document. The export paths are `/tmp/retrodisasm-kirby-investigation-20261029.bundle` and `/tmp/retrodisasm-kirby-investigation-20261029.tar.gz`, with adjacent checksum files. Create and verify these exports after each checkpoint commit. The preceding exports use the names `retrodisasm-interrupt-callbacks-20261029` and `retrodisasm-bank-inputs-20261028`. Section 2 gives the restore procedure. The committed bundle replaces `current-worktree.patch` and `current-untracked/`; do not apply these older files over the bundle.

Read section 5 for current validation, section 10 for the next steps, and sections 12-17 for the file lists. An earlier source identity is `table-boundary-20261028/commit-source-manifest.json`, with 470 input hashes. The native manifest differs only in the later source-confidence regression test; production code is equal. `dispatch-20261028/commit-source-manifest.json` identifies the stream-loop stage; its native manifest differs only in two tests. `initializer-20261028/production-source-manifest.json` identifies the record-input stage; `resume-20261028/fallback-commit-source-manifest.json` identifies the entry-order stage. Documentation is outside these source manifests.

The objective is to improve static disassembly of NES ROMs that change PRG banks. Keep exact reassembly. Use execution samples to measure the result. A sample must not become a static-analysis hint unless the run is explicitly marked as hinted.

Commit `59827e1` is a checkpoint of unfinished work. It contains all 83 then-pending Go files: 4,153 added lines and 217 removed lines. `GOWORK=off make lint test` passed on that exact source, including race tests. All 476 source input hashes and index blobs were checked. The working tree was clean after that commit. The resume investigation uses the current source and does not assume that these earlier checks cover later changes.

Known ROM quality regressions remain. Do not report the checkpoint as a completed quality phase. Do not use the older coverage percentages below as measurements of `59827e1`.

The transfer snapshot archive is `/tmp/retrodisasm-resume-20261028.tar.gz`. Copy it and its adjacent `.sha256` file before the old PC or `/tmp` is cleared. It contains the branch bundle at `0b935e4`, a patch for tracked changes, the three then-untracked Go files, the earlier document, and selected evidence. It also contains the earlier `59827e1` archive. ROM files, compiled tools, and the local wiki copy are excluded. Section 11 lists both archive layouts.

That archive is fixed at the handoff before the final corpus run and stage commit. It restores the candidate code before the comment correction. This repository document has later results. Transfer the latest branch and document as well when available. Keep the newer document if the archive has an older copy.

The earlier `/tmp/retrodisasm-resume-59827e1.tar.gz` is historical. Its bundle ends at `59827e1`. It cannot restore the current HEAD or the current unfinished changes by itself.

## 2. Start on another PC

1. Copy the latest source bundle, supplement archive, checksum files, and this document before the old PC or `/tmp` is cleared. Prefer the stage export paths in section 1. The supplement contains the latest bundle, document, current corpus reports and samples, comparison tools, source manifests, and the fixed older handoff archive. ROMs, wiki files, compiled tools, and older intermediate reports are excluded.
2. Verify the archive checksum and `files-sha256.json`. Clone `source.bundle` into a new checkout. Check the branch and `git rev-parse HEAD` against `handoff.json`. Verify the source and document hashes against the declared manifest. Do not apply an older snapshot patch to this committed source.
3. Read `AGENTS.md` and the applicable `.claude` guidance. The old absolute shared-guidance path can differ on the new PC. Its source was `code.cornel.contact/ai/aidotfiles`. Check `git status --short` and `go.mod`. Preserve any later local changes. Do not reset, restore, stash, clean, or overwrite work.
4. Copy and extract `/tmp/retrodisasm-resume-20261028.tar.gz` separately. It supplies the frozen emulator and older helper tools and reports. Its nested historical archive supplies `cases.json` and the accepted baseline at `319b2b0`. Its bundle ends at `0b935e4`; do not use that older bundle or its patch to replace the latest source.
5. Restore the ROM corpus separately under `internal/testroms/nes`. ROMs, compiled tools, and the local wiki are excluded from the fixed archive. Check PRG checksums and sizes against the reports. Install the tool versions in section 3.
6. Restore the later phase evidence beside the historical evidence. `swords-20261028/case-index.json` records all 46 case keys, relative ROM paths, original case entries, and the five case-list hashes. Use it to verify ROM names; do not infer a name from a numeric key. Runners, overlays, module replacements, and report-pair files can contain old absolute paths. Adapt those paths to the new checkout and scratch root. Do not change report contents or replace saved samples. Section 8 gives the tool build and comparison workflow.
7. Read the current status in section 5 and continue the first incomplete target in section 10. Old state files and terminal session IDs are history. The fixed archive does not contain all later stages.

Example for a source bundle, with paths selected on the new PC:

```sh
git clone -b bank-views-emulation /path/to/latest.bundle /path/to/new-checkout
cd /path/to/new-checkout
git rev-parse HEAD
git status --short
```

Create a new bundle after each completed-stage commit. This requires no push:

```sh
git bundle create /tmp/retrodisasm-latest.bundle bank-views-emulation
git bundle verify /tmp/retrodisasm-latest.bundle
```

Keep the latest bundle and document with the fixed archive. The archive's `current-cases.json` and historical `cases.json` describe their own report generations. Use the later phase pair files for later comparisons. A name such as `current` or `final` does not establish source identity or acceptance. Check the source manifest, saved sample, PRG identity, hint mode, terminal result, and comparison.

## 3. Tools and dependencies

| Item | Recorded value |
|---|---|
| Go language version | `1.25.0` in `go.mod` |
| Measured Go compiler | `go1.27.3`, recorded in `swords-active-20261029/corrected-native-build.txt` |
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

### Fresh baseline: `fae968b`

The tool `internal/cmd/qualityprobe` has four commands:

- `sample [-frames n] [-timeout d] rom sample.json.gz` records an execution sample.
- `measure sample report -- [retrodisasm options] rom` disassembles the ROM and writes the report. It checks the reassembly only when the options contain `-verify`.
- `show [-all] report` shows the summary. With `-all`, it also shows each missing view, conflict view, raw view, output issue, and observed warning.
- `compare [-details n] before after ...` compares report pairs. The exit status is 1 when a report has a regression.

`internal/cmd/qualityprobe/corpus.sh` runs the 46 cases in `cases.txt`. All runs use the samples in `<runs>/samples`, so that each comparison uses the same sample. Each run writes `report/`, `log/`, `results.tsv`, and `source.txt`. The measure step uses `-a ca65 -verify` and deletes the assembly output. Example commands, from the worktree root:

```sh
GOWORK=off CGO_ENABLED=0 go build -o ../quality-runs/NAME/qualityprobe ./internal/cmd/qualityprobe
internal/cmd/qualityprobe/corpus.sh run -j 3 -t 1500 -b ../quality-runs/NAME/qualityprobe -r ROMDIR ../quality-runs/NAME
internal/cmd/qualityprobe/corpus.sh compare ../quality-runs/BEFORE ../quality-runs/NAME
```

Keep run outputs out of `/tmp`. The `/tmp` quota is shared, and full outputs filled it before. On this PC, the runs are in `quality-runs/` next to the worktree directory. Each job has a memory limit of 3 GiB.

The baseline at `fae968b` has 42 complete reports. Each of these ROMs reassembles exactly. Cosmic times out at 1,500 seconds. The pinned emulator does not support mapper 232, so the three Quattro samples fail. The older Quattro samples came from a frozen emulator source that is not on this PC.

| Mapper | ROMs | Decoded / sampled starts | Coverage | Conflicts |
|---|---:|---:|---:|---:|
| 1 | 1 | 2,628 / 2,630 | 99.92% | 2 |
| 4 | 1 | 3,917 / 3,975 | 98.54% | 3 |
| 7 | 2 | 2,748 / 2,943 | 93.37% | 0 |
| 66 | 1 | 2,251 / 2,251 | 100.00% | 0 |
| 71 | 11 | 37,965 / 38,909 | 97.57% | 1 |
| 79 | 15 | 33,336 / 36,162 | 92.19% | 5 |
| 111 | 10 | 37,809 / 37,928 | 99.69% | 6 |
| 180 | 1 | 3,492 / 3,492 | 100.00% | 0 |
| All | 42 | 124,146 / 128,290 | 96.77% | 17 |

The largest gaps at this baseline, as missing starts / sampled starts: Deathbots 1,209 / 3,768, Trolls on Treasure Island 872 / 2,003, Stunt Kids 524 / 6,059, Dudes with Attitude 519 / 2,586, Micro Machines 354 / 3,133, Krazy Kreatures 222 / 3,719, Double Dare 195 / 1,186, Anguna 90 / 5,410, Dizzy the Adventurer 66 / 3,763, and Kirby 58 / 3,975.

### Completed stage: register-argument callbacks

A caller can load a word into two registers with immediate loads, and then call or jump to a helper. The first two instructions of the helper store the two registers in RAM. An interrupt handler later jumps through that RAM word. Double Dare uses this form for its continuations. `callback_register.go` records the stored word as a callback assignment. The existing callback rules follow the word only when an indirect JMP in the same bank view uses the same RAM bytes.

The loads can be in code that a jump from a later context reaches. The new sequence rule `sequenceNoEntry` permits this. It rejects the sequence when a branch or a context entry can enter it after the first load.

The comparison with `fae968b` uses the same samples. It has 42 reports and no regression. Double Dare decodes all 1,186 sampled starts; the baseline decodes 991. Mapper 7 increases to 2,943 / 2,943, and the total increases to 124,341 / 128,290. Battletoads-Double Dragon adds 382 starts outside the sample. There, `ldx #$97; ldy #$83; jmp $85CF` supplies `$8397`. The helper stores X and Y at `$2A/$2B`, and the code at `$FDFD` executes `jmp ($2A)`. The new code at `$8397` is a game loop with PPU and APU writes. Kirby adds 29 starts outside the sample at `$FB43` in the fixed bank. There, `ldy #$43; ldx #$FB; jmp $CB62` supplies the word, and the helper stores Y and X at `$33/$34`. The new code writes the PPU scroll and the MMC3 CHR banks, as a raster IRQ handler does. The output has no `jmp ($33)`. The IRQ vector is `$0029` in RAM, so the use is probably a recorded RAM interrupt program. This last point is not verified.

Double Dare adds one `code-as-data` warning outside the sample, at ROM `$00081C` (`$881C`). The baseline already decodes a false `INC $D6,X` at `$881D`. Its bytes are in the true `JSR $D6F6` at `$881C`. The new code shows this older false owner. It is not a new loss.

The gate `GOWORK=off make lint test` passes on the exact source of this stage.

### Completed stage: interleaved index alignment

An interleaved dispatcher needs an index that selects complete words. Before this stage, the explorer required a known low bit of the index. A program can keep the index in RAM, so that the low bit is unknown. Now the explorer also accepts an unknown low bit when the word at the first odd offset is invalid. Then only the even offsets can hold the table. The same rule applies to stepped dispatchers, where one index step is between the two loads. A known index with the wrong parity for the step gives an odd table offset. The parser also requires a known even offset for a stepped table.

The comparison with the register-argument stage uses the same samples. It has 42 reports and no regression. Only Deathbots changes: it adds 303 sampled starts and 198 starts outside the sample. The total increases to 124,644 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

### Completed stage: caller word tables

A caller can load the two pointer bytes of a jump helper from one table of words. Before this stage, the caller analysis accepted only separate byte arrays. Now it also accepts two loads of adjacent bytes with the same index value, in either order. An index step of one between the loads can also select the second byte from the same base address. The index scan of callback tables also continues before a conditional branch, because the code after the branch keeps the register values. A branch destination still ends the scan.

The comparison with the interleaved-alignment stage has 42 reports and no regression. Deathbots adds 830 sampled starts and 455 starts outside the sample. Battletoads-Double Dragon adds 1,375 starts outside the sample in 48 regions of bank 0, and the new code is plausible. It loses two starts at bank 0 `$FF71-$FF76`: the bytes there are `jsr $FF6E` inside the `$FF6E` bank switch helper. In bank 0, this call never returns, so a correct program does not execute these bytes. The total increases to 125,474 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

Battletoads-Double Dragon also adds one false code start at bank 2 `$F664` in a data table, with one `unofficial` warning. The new paths reach `$F664` in more mapper states than the widening limit. The explorer then joins the states and guesses the bank again, and the plausibility probe accepts bank 2. The probe follows `bmi $F670` into real code, and that path uses the complete budget of 64 instructions. The probe does not check the bytes after the branch, which include the unofficial opcode `$04` at `$F669`. Queue item 5 records this problem.

### Completed stage: interrupt JMP opcode stores

An interrupt vector can point to a `JMP` instruction in RAM. Before this stage, the explorer recorded the target only when one path knew all three instruction bytes. Trolls on Treasure Island and Dudes with Attitude store the `JMP` opcode at reset and store the target word later in another function. Now an immediate load and a store of the `JMP` opcode to the RAM entry of an interrupt vector mark the next two RAM bytes as a callback pointer. The static analysis then follows the literal words that the program stores in this pointer. With more than one mapper state, the opcode store must be explored code.

The comparison with the caller-word-table stage has 42 reports and no regression. Dudes with Attitude adds 352 sampled starts and 198 starts outside the sample. Trolls on Treasure Island adds 364 sampled starts and 197 starts outside the sample. No other report changes, and there is no new warning. The total increases to 126,190 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

### Completed stage: inline switch helpers

Trolls on Treasure Island calls a switch helper at `$EC00`. The inline data after the call has a 16-bit count, then 4-byte records of value and target, then a default target. The helper pulls the return address into a zero-page pointer and does not return to the call. Trolls and Dudes with Attitude have one mapper state, so only the static analysis decodes them. Now the static analysis evaluates all paths of such a helper for each call, with the known return address and inline bytes. If each path ends at an indirect `JMP` with a known target, the inline bytes are data and the targets are code. Paths that reach an earlier state end, so that the number of paths does not double for each record. The explorer also finds the read position of a reader loop after branches and register operations.

The comparison with the interrupt-JMP stage has 42 reports. Trolls adds 418 sampled starts and 9,614 starts outside the sample, and all 11 switch calls are resolved. Dudes with Attitude adds 114 sampled starts and 1,566 starts outside the sample. The total increases to 126,721 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

The comparison marks Trolls as regressed because it loses one sampled start at `$8499`. This byte is `$2C`, a `BIT` absolute that skips the next instruction, and a real `jsr $849A` at `$B7E4` enters the skipped instruction. The program executes both starts, but the output can show only one of them. The output now shows `$849A` as code and `$8499` as a byte, and the overlap is one new conflict. Dudes with Attitude has a new raw overlap of the same type at `$8411`. Trolls has three new warnings after calls of `$E9B7`. This helper pulls more than its own return address, so its calls do not return. The output still decodes the bytes after these calls as code. Dudes with Attitude has one new `code-as-data` warning at `$84FF` from the false jump engine at `$EEB7`. The next stage removes this warning.

### Completed stage: helpers that continue after the call

Trolls on Treasure Island has helpers at `$EB63`, `$EB77`, and `$EB8B` with 36 calls. Dudes with Attitude has helpers at `$EEB7` and `$EECB` with 16 calls. Each helper pulls its return address, adds one, saves the return address of its caller, and executes `jmp ($16)`. Before this stage, the analysis treated these helpers as inline jump-table dispatchers, because they remove the return address before an indirect jump. Then the bytes after their calls became table entries. Now the analysis applies the linear helper code with two return addresses. If the jump goes to the address after the call for both values, the helper is not a dispatcher, and the code after its calls continues.

The comparison with the inline-switch stage has 42 reports and no regression. Trolls adds 90 sampled starts and 860 starts outside the sample. Dudes with Attitude adds 52 sampled starts and 814 starts outside the sample, and it loses all its 7 warnings, also the `$84FF` warning of the previous stage. The total increases to 126,863 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

### Completed stage: zero first word in jump tables

Krazy Kreatures dispatches through two external jump tables at `$D419` and `$D423`. The first word of each table is `$0000`, and the program dispatches only the indexes from one. Before this stage, the table scan stopped at the invalid first word, and the targets were not decoded. Now the scan of an external table continues after a first zero word. A word that is code, has a code hint, or has code evidence still ends the scan first. A zero word after the first word ends the scan.

The comparison with the call-continuation stage has 42 reports and no regression. Krazy Kreatures adds all 222 missing sampled starts and 438 starts outside the sample. Micro Machines adds 497 starts outside the sample from the tables at `$DE77` and `$E189`. Double Dare adds 1,578 starts outside the sample from eight bank 7 tables between `$A153` and `$AFB0`. Each of these tables ends directly before its first target. The total increases to 127,085 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

Double Dare also has 57 new warnings and 14 removed warnings outside the sample. They are in bank 4 graphics bytes, for example at `$87A9`, `$88C6`, and `$A2E7`. The new bank 7 code at `$A2E4` calls a far-call helper through `$A0A6` and `$FFD0`. This helper keeps the return bank in `$17` and selects it again after the call. The output decodes the return address `$A2E7` in bank 4, so the return bank is not known there. The cause is not known yet; queue item 6 describes the next check.

### Completed stage: plausibility probe order

The bounded code check of a guessed bank shares one budget of 64 instructions with all branch paths. Before this stage, the check followed a branch target before the bytes after the branch. A long target path could use the complete budget, so that the check accepted bytes that it did not examine. Battletoads-Double Dragon decoded a false start at bank 2 `$F664` for this reason. Now the check examines the linear path first and keeps the branch targets for later. The regression test fails with the old order and passes with the new order.

The comparison with the zero-first-word stage has 42 reports and no sampled change. Battletoads-Double Dragon shows `$F663` as data again and loses its warning at ROM `$017669`. Outside the sample, the total warnings decrease from 67,343 to 67,335, and the decoded starts increase by 91. Kirby's Adventure, Incident, Swords and Runes III, and Nescape have the largest changes in both directions. The total stays at 127,085 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

### Completed stage: callbacks across bank views

Stunt Kids stores literal continuation addresses, for example `$D577`, `$CE6F`, and `$C914`, in `$017E/$017F`. The stores are in banks 1 and 6 and in the fixed bank 7. The `jmp ($017E)` is in bank 0 at `$A6DD`. Each bank view has a separate analysis, so the targets were not followed before this stage. Now the analysis of each view returns its literal pointer stores in explored code and the pointers of its indirect jumps. A store in one view supplies an entry for a jump in another view if the target maps to the same ROM bytes in both views.

The first version added false code to Ultimate Stuntman: 42 new warnings and false code in banks 0, 3, 6, and 8. This game stores fixed-bank targets in `$01FE/$01FF` and jumps through this pointer in the same banks. These targets entered the exploration again from other views, and the new paths decoded false code. Its local dispatchers also store `$01FE/$01FF` from a table directly before `jmp ($01FE)`. Three rules remove the false code. A jump does not use the stores of other views if the linear code before it stores a byte of its pointer. Only literal pairs supply targets, not table assignments. A target that a view connects with its own store and jump is already code in that view, and the other views do not start at it. Pointers that `(pointer),Y` data accesses also use are excluded, as in the analysis of one view. The regression test has cases for a fixed-bank target, a switched-bank target, a jump after a local store, and a shared data pointer.

The comparison with the probe-order stage has 42 reports and no regression. Only Stunt Kids changes: it adds 520 sampled starts, 239 starts outside the sample, and no warnings. The total increases to 127,605 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

### Completed stage: inline readers through helpers

Micro Machines calls a reader at bank 13 `$9B92` from six far-call targets. The reader pulls the return address into `$1F/$20`, reads variable records through `jsr $9C04`, and ends with `jmp ($1F)` after a negative control byte. Two problems made the pointer unknown, so the code after the inline data was not decoded.

- The reader calls a decoder at `$FEF6` with an inner loop that writes `sta $16,X`. The step `dex` is in the loop body and not directly before the branch back, so the X values of the iterations joined. Then the indexed write could change all zero-page bytes, also the pointer. An outer loop also entered the inner loop again on the counter path of the last iteration of the earlier run.
- The read position scan stopped at `jsr $9C04`, so all records used one path.

Now a counter step can also be in the loop body. The body must step the register once, must not load it, and must write RAM with an index from it. A zero test after the step must leave the loop, optionally after a compare with an immediate value. The investigation measured that without this bound a loop like `inx; cpx $D2` made up to 256 paths. An edge from outside a counter loop to its start leaves the counter path of the earlier run. The read position scan continues in the function of a direct call. A background investigation found the two problems. Its first version reset the counter path at each load of the counter register. That version added false code to Ultimate Stuntman bank 4, because a load after the loop exit joined the separate iteration paths. The loop entry rule replaces it.

The comparison with the cross-view callback stage has 42 reports and no regression. Micro Machines adds 171 sampled starts and 650 starts outside the sample. Stunt Kids loses 138 starts and 19 warnings outside the sample. One of them is the false start at bank 7 `$D47D`. The previous output reached the real code at `$D3D4-$D462` only through this false start. MiG-29 has 50 new and 34 removed warnings outside the sample, and Linus Spacehead's Cosmic Crusade has 14 new and 45 removed warnings. Outside the sample, the total warnings decrease from 67,335 to 67,294, and the decoded starts increase by 507. The total increases to 127,776 / 128,290 sampled starts, with 17 conflicts. The gate passes on the exact source of this stage.

### Completed stage: far-call and jump helper inputs

Micro Machines selects 14 far-call targets through the dispatcher at `$FB8D`. X selects a record in the table at `$FCB8`. The dispatcher copies the target to `$0353/$0354`, selects the bank, and calls `$FBAD`, which only executes `jmp ($0353)`. Two input limits joined the call inputs, so the later targets were unknown. The dispatcher kept exact CPU inputs for only eight combinations, and `$FBAD` kept exact RAM inputs for only two pointer values. Now a short helper that stores a bank and then calls, with no branch before the call, keeps each combination of CPU inputs. A short helper that jumps through a RAM pointer keeps each pointer value.

The first measurement of this change added 84 starts and 58 warnings in Double Dare bank 4. These starts were tile data. Each AxROM bank starts with `jmp ($000D)`. A call such as `lda #$05; sta $8000` writes to a ROM byte of `$6C`. The board wiring of AxROM is unknown, so the analysis also checked the bus-conflict value `$04`. It explored the far-call target in bank 4 as known code. Before this stage, the joined pointer hid these targets. Now, when the written value and the bus-conflict value differ, the state after the bus-conflict value is a guess. A program for a board with bus conflicts writes a value that the ROM byte also holds. This applies to UxROM, AxROM, GxROM, and Color Dreams without a submapper. It also removes the false decode at Double Dare bank 4 `$A2E7` from queue item 6.

The comparison with the inline-reader stage has 42 reports and no regression. Micro Machines adds 28 sampled starts and 2,139 starts outside the sample. Double Dare loses 366 starts and 272 warnings outside the sample; the checked starts are tile data. Battletoads-Double Dragon loses 338 starts outside the sample. Two of them, at bank 0 `$F133` and `$F911`, start in the operands of other instructions. The checked functions at `$944D` and `$97A3` were reached only through these starts. Outside the sample, the total warnings decrease from 67,294 to 67,010. The total increases to 127,804 / 128,290 sampled starts with 17 conflicts. Cosmic Spacehead completed within the 1,500-second limit in 1,352 seconds and decodes all 2,426 sampled starts; the earlier stages did not complete it. The gate passes on the exact source of this stage.

### Completed stage: wait loops after a stack pointer save

Micro Machines did not decode bank 13 `$82D3`. The far call at `$F71F` runs `$9E1A`, which waits in `jmp $F9F6` until NMI. Before the wait, the inline reader `$9B92` calls `$9376`. This helper stores the NMI continuation `$FB7A` at `$0301/$0302`, stores X and Y at `$0303/$0304`, and stores the stack pointer plus 2 at `$21`. The NMI vector `$0300` is a RAM trampoline. The handler at `$FB7A` restores the stack pointer from `$21` and jumps through `$0303` to the address that X and Y gave. The program then continues after the wait and returns to the caller of `$9E1A`. The exploration did not continue after the wait, so it did not reach the next far call at `$F722`.

Now a function that saves the stack pointer with `TSX` and a store of X to RAM marks its analysis. The mark goes to its callers and through jumps to other windows. When such a function waits in a jump to itself, the analysis continues at its callers with unknown CPU registers. A helper that saves the stack pointer and stores X or Y in RAM keeps each combination of CPU inputs, because the interrupt pointer needs the exact stored value.

Rejected variants:

- A wait loop that continues at the callers in all functions. Ultimate Stuntman lost one sampled start and added one conflict. Many of its functions wait in `jmp *` for NMI, and their callers do not continue.
- Exact CPU inputs for every short helper that stores X or Y. MiG-29 added 191 warnings and took 679 s instead of 373 s. Linus added 46 warnings. Sara Parker took 77 s instead of 25 s.
- A wait loop that skipped the normal jump target. NEScape lost the sampled start bank 11 `$C082`, a `jmp $C082` wait.

The comparison with the far-call stage has 43 reports, including Cosmic Spacehead, and no regression. Micro Machines adds 155 sampled starts and now decodes all 3,133 sampled starts. Outside the sample, it adds 432 starts and 3 warnings; see queue item 8. No other report changes. The total increases to 127,959 / 128,290 sampled starts without Cosmic Spacehead, with 17 conflicts. Cosmic Spacehead completes in 1,382 seconds. The run times of the corpus jobs are not controlled measurements, because other jobs ran at the same time; Micro Machines took 24 s, as before. The gate passes on the exact source of this stage.

### Completed stage: helpers that call a bank helper

Deathbots selects banks with the helper at `$FF68`. The helper calculates the bank from A with `AND`, shifts, and `ORA`, and then calls `$FFED`, which writes the bank to `$4100`. The reset code calls `$FF68` with A = 0 and then executes `jmp $8015`. The exploration kept exact CPU inputs of `$FF68` for only eight combinations. After the inputs were joined, the bank after the reset call was unknown. The analysis then also guessed the jump target `$8015` in bank 1. That address is in the operand of a bank 1 instruction, so the output did not decode the bank 1 code from `$8014`.

Now a short helper that calculates the bank from its CPU inputs and then calls a short bank helper keeps each combination of CPU inputs. The helper must not branch or load a register before the call. A helper that calls itself is no bank helper.

Rejected variants:

- No load condition. Sara Parker took 568 s instead of 25 s. Its far-call wrapper `$FF42` pushes A, loads `$0203`, and calls `$FF00`.
- A condition only for loads from RAM. Kirby added 6 false starts and 1 warning outside the sample, in data at `$BDDF` and `$BDE8` of several banks. Helpers such as `$EF90` (`lda #$12; jsr $F025`) and `$E640` (`lda #$38; jsr $F052`) select a constant bank. The rule also matched helpers that call them first, for example `$EF85`.

The comparison with the wait-loop stage has 43 reports and no regression. Only Deathbots changes: it adds 38 sampled starts and removes 3 conflicts. Outside the sample, it removes 5 starts and 5 warnings. The total increases to 127,997 / 128,290 sampled starts without Cosmic Spacehead, with 14 conflicts. Outside the sample, the total warnings decrease to 67,008. Cosmic Spacehead completes in 1,408 seconds and decodes all 2,426 sampled starts. A separate run of the wait-loop stage and an intermediate version of this stage at the same time took 1,605 s and 1,597 s for Cosmic Spacehead. The gate passes on the exact source of this stage.

### Completed stage: script interpreter tables

Dizzy the Adventurer runs scripts in bank 5. The interpreter at `$8000` loads the start of script `$6C` from the word table at `$803A` into `$9B/$9C`. It compares the pointer with the start of the next script and returns at the end. Then it reads a routine address through `($9B),Y` into `$28/$29`, adds 2 to the pointer, pushes the return address `$800D`, and executes `jmp ($28)`. The table data pointers did not apply for two reasons. The data read follows the branch of the end check, and the linear scan stopped at this branch. Also, no check bounds the index `$6C`. Thus the analysis did not reach script 23 at `$80EE`, which lists the routines `$8B36`, `$9121`, `$9850`, `$9881`, and `$9CDB`.

Now a table data pointer also applies when an indirect `JMP` follows a read through the pointer. The scan for the read and the jump follows both paths of forward branches. For such an interpreter, an offset table needs no index bound. Its words must not decrease, and the first word must point to the byte after the table.

Rejected variant:

- The same two rules without the indirect `JMP`. Sara Parker took 90 s instead of 18 s in a separate run. The table at `$B0F2` supplies argument words for a call to `$81D4`, and each word added call contexts. Fantastic Adventures of Dizzy added 106 warnings outside the sample. Cosmic Spacehead did not complete in 2,400 s.

The comparison with the previous stage has 43 reports and no regression. Only Dizzy the Adventurer changes: it adds the 66 missing sampled starts and now decodes all 3,763 sampled starts. Outside the sample, it adds 1,572 starts and no warning. Its run time increases from 6 s to 15 s. The total increases to 128,063 / 128,290 sampled starts without Cosmic Spacehead, with 14 conflicts. Outside the sample, the total warnings stay at 67,008. Cosmic Spacehead completes in 1,253 seconds and decodes all 2,426 sampled starts. The gate passes on the exact source of this stage.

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

### Completed stage: CPU bank inputs and returned word tables

Source base: `f94c108`. The full run attempts 46 ROMs. Forty-five reassemble exactly, with 63 completed reports and no new sampled loss or conflict against the source base. The gains are 136 Ultimate Stuntman starts, 24 Project Blue starts, nine Spook-o'-tron starts, 21 Storied Sword starts, and 505 Swords starts. The sum is 695. `evidence-validation-summary.log` records the result. Cosmic reaches the 600-second deadline with two workers and has no complete report. The three remaining regressions against `319b2b0` are Kirby 600, Arcade, and Sports.

Implementation constraints:

- Request CPU inputs before arithmetic removes their source in short bank helpers. Keep exact CPU variants for these helpers. Read the helper in the caller's mapper state before entry-state inheritance. Ordinary functions keep the eight-variant limit. Tests cover 16 selectors through A, X, and Y, three bitwise operations, speculative paths, returned banks, RAM shadows, and unknown selectors. The old source fails at selector 0; an input-demand-only correction fails at selector 8.
- Record executed indirect ROM reads copied to a RAM word. A later matching indirect jump permits other table words as independent speculative roots with fresh registers and no selected caller return site. Reject RAM sources, mapper-register destinations, source-pointer overlap, unused pointers, and an invalid table boundary. Tests cover both byte orders, ordinary RAM, mirrors, and mapper-34 register/RAM overlap. Numeric target agreement is a heuristic; it does not prove complete pointer provenance or execution of every callback.
- Key data-pointer choices by physical source bytes, code origin, function context, and evidence strength. One physical source page shares a path span; byte offsets and high-byte distances keep word pairs separate. The regression reduces 256 cache entries to one while retaining all choices. Retire obsolete cache entries without reuse of path IDs.
- Read RTS table bytes that an earlier path decoded as code, without changing that code. Explicit code hints and pointer records still stop the scan.
- Continue a limited round only when a new entry has primary evidence or a recorded interrupt origin. Keep its speculative entries too. An unlimited round can continue with speculative entries alone. The location limit stays at 1,048,576 and the round cap stays at eight. Tests check bank selection after a new primary destination, speculative-only termination, no new destinations, and interrupt admission.
- Keep conditional fall-through past an inferred immediate operand only for a parsed local loop. The alternate operand must be one official one-byte instruction and must rejoin the original next byte. Official parsed code must connect that byte to the backward branch; conditional edges stay in the loop. Executed and known static owners remain protected. Tests reject returns, external edges, unofficial code, incompatible owners, and disconnected bodies.

The fixed samples and hint mode are unchanged:

| Sample measure | `f94c108` | This stage |
|---|---:|---:|
| Incident decoded starts | 4,689 | 4,689 |
| Storied Sword decoded starts | 4,348 | 4,369 |
| Swords decoded starts | 1,518 | 2,023 |
| Swords missing starts | 546 | 41 |
| Swords operand conflicts | 1 | 0 |
| Swords warnings | 143 | 113 |

The Swords helper at `$E794` is `98 8D 05 04 09 70 8D 00 50 85 07 60`. Its stores are `$0405` and `$07`; the first diagnostic incorrectly read `$30`. A direct probe returns known bank 13 and A = `$7D`. The callback producer is bank 0 `$E276`: `$E13A` copies a word from nested ROM tables, and `$E12C` jumps through `$0000/$0001`. The table rule recovers the drawing path through `$068286@$8286`. The remaining 41 sampled starts are in bank 0, first at `$0040E3@$C0E3`.

Cold-output review is in `evidence-pilot-output-review.json` and `evidence-cold-review-summary.json`. Sixty-one complete report objects equal the previous `loop` reports. Linus has no completed previous-candidate report. Sports changes only unsampled fields: 55 fewer decoded starts and seven fewer warnings than that candidate. Kirby code views and warnings equal `f94c108`. Storied Sword adds three observed `bad-target` warnings at physical `$04EF8C`, `$076F8C`, and `$07EF8C`. They target `$EF7A`, the `$98` operand of `CMP #$98` at `$EF79`, which can also execute as `TYA`. The owner stays intact and output uses an encoded relative expression. The sample still misses that overlapping target.

Unsampled code remains uncertain. Ultimate Stuntman adds 229 warnings and removes 86, including 188 added unofficial-instruction warnings. Linus adds 101 warnings and removes six; 85 additions are unofficial instructions, and all are outside the sample. Its 2,357 sampled starts remain decoded with no conflict. Gumshoe adds 12 unobserved unofficial-instruction warnings. These changes are not proof of useful code discovery. Do not inflate sampled results with unsampled code or raw records.

The unrestricted-round candidate times out at 600 seconds on Linus with one worker. The current one-worker run finishes in 575.84 seconds and reassembles exactly. This repairs the introduced timeout; it is not a speed gain against `f94c108`. The earlier trace records limited rounds of 126.31, 224.79, and 211.59 seconds, with 1,470, six, and zero new primary entries. All have zero data-pointer cache pages. The fourth round starts before timeout. This rejects the path cache as the cause and supports the confidence-based round rule. Repeated limited rounds remain costly.

Keep these rejected approaches and diagnostic limits:

- Broader conditional-branch admission passed samples but added 281 unobserved Kirby warnings. An immediate-operand guard left five warnings and three unofficial records. The local-body rule removes these additions. See `final-completed-output-review.json`, `join-kirby-cold-review.json`, and `conditional-loop-before.log`.
- The old limited-round cutoff loses 31 Incident starts and 24 Project Blue starts. RTS-table read order accounts for 30 Storied Sword losses; the local overlap rule repairs three more and adds 21 starts. Do not restore a blanket limited-round cutoff.
- `word-record`, `callback`, `combined`, `fallthrough`, context-free `stable-choice`, `coverage-queue`, literal bank-call `preparation`, and explicit `replay` prototypes do not repair the old 31/33 losses. Coverage queue changes are slower. Fixed-address separate roots are diagnostic, not a generic fix.
- The old Incident profile has 900,728 root states, including 895,694 active-path states, with no stale owner. Storied Sword stays below the location budget. Their losses do not share one budget cause. Incident has eight 32 KiB banks; the first probe incorrectly assumed sixteen. Its helper at `$F73F` is `TAX; ORA #$70; STA $5000; RTS`. An isolated `$E6C6` probe reaches `$E6D6`; this does not prove production reach. Output code, entry markers, and solver execution are different evidence.

The quality report still omits `mapper.Exploration.Limited`. A later measurement change should expose bounded-analysis status and test report compatibility. An absent field does not prove complete exploration. Preserve saved samples and frozen dependency identity when the report format changes. Source and report filenames retain historical names; a name such as `final` does not establish acceptance.

### Interrupt callback checkpoint

Source base: `8917abb`. Evidence is in `/tmp/retrodisasm-check/swords-active-20261029/`. The native diagnostic reproduces the saved 600-frame Swords sample exactly. The static diagnostic reproduces its complete baseline report. NMI calls `$E12F`, which jumps through `$0002/$0003`; callback `$E23A` calls `$C0E3`. The main loop writes that pointer from the ROM table at `$E191`. The old interrupt-pointer scan stops at NMI's branch and call, so interrupt roots do not receive the observed pointer.

The implementation retains all pointer candidates found on short control-flow paths. Paths share the existing 16-instruction limit and a visited-work list. Calls supply their actual return bytes to the prefix stack and apply the existing RAM stack-write rule. Return continuations are not scanned. Mapper writes still require known values. Interrupt replay supplies only the observed pointer and uses fresh CPU registers and other RAM.

`corrected-source-manifest.json` records 475 inputs. `corrected-gate.log` passes the full lint and race-test gate. Regression tests fail before the control-flow change and pass after it. They cover both branch directions, all eight branch opcodes, direct calls and jumps, RAM mirrors and page wrap, two dispatchers, return-byte bank selection, handler overwrites, loops, unsupported returns, and unknown bank writes. Review found that the first scanner omitted JSR's RAM stack effect. `stack-call-before.log` proves that it incorrectly retained a known byte in `$0100`. The corrected tests reject that byte and preserve zero-page and cartridge-RAM values; see `stack-call-fixed.log`.

The Swords report decodes all 2,064 sampled starts, with zero missing starts, zero conflicts, and exact reassembly. It gains 41 starts over `8917abb`. Warnings rise from 113 to 143, all outside the sample. The Double Dragon report improves from 1,746 to 1,757 decoded starts without a loss or new conflict. Its warnings remain at 36. `corrected-pilot-cold-review.json` records the warning and unobserved-output changes. Swords adds 771 unobserved decoded physical starts and loses 36. These starts are not independent proof of correct code discovery.

The corrected full run attempts 46 ROMs with two workers and unchanged fixed samples. It completes 44 ROMs and 62 reports. A separate Linus retry increases this to 45 exact ROMs and 63 reports. All 63 reports have no sampled regression against `8917abb` and gain the same 52 starts. Linus and both Kirby reports are completely equal to that checkpoint's reports. The three known regressions against `319b2b0` remain: Kirby 600 loses 3 CPU starts with 2 new conflicts; Arcade adds 1 conflict; Sports loses 84 starts with 5 new conflicts. See `final-corpus-head-comparison.jsonl`, `final-corpus-accepted-comparison.jsonl`, and `final-corpus-output-review.json`.

Cosmic times out at 600.20 seconds. The two-worker Linus run times out at 900.29 seconds; its separate retry completes in 1,207.77 seconds. The retry uses one worker, the same binary and sample, and a 1,800-second deadline. GNU time records 1,265.23 user CPU seconds, 8.81 system CPU seconds, and 1,876,096 KiB peak RSS. The command, log, resource counts, and terminal result use the `linus-isolated` prefix. `linus-report-equivalence.json` records complete report equality with `8917abb`.

Several other cases take approximately twice their earlier wall time. `contention-observation.json` and `isolated-contention-observation.json` record host CPU pressure. This does not establish a source regression or its cause. Earlier runs did not record matching CPU and memory counts. Treat these wall times as observations, not a controlled performance comparison. No other agent-started native, build, test, lint, or profile job ran during the separate Linus retry.

`corrected-measurement-input-manifest.json` records the native binary, adapter, module file, and frozen emulator. `corrected-native-build.txt` records Go and dependency identity. The first candidate's `interrupt-corpus` results precede the stack-RAM correction. Keep its failure proof, but use `corrected-corpus` results for current acceptance.

Next: diagnose the remaining quality regressions and analysis cost in section 10. Keep Cosmic's missing measurement explicit. Do not add an unmeasured input filter or increase exploration limits to hide a timeout.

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
| Swords and Runes | The interrupt-callback change recovers all 41 remaining starts, including physical `$0040E3`, CPU `$C0E3`. The saved sample has 2,064 decoded starts and no conflict. Unsampled code still needs review; see section 5. |
| Ultimate Stuntman, `m071-11` | The `loop` candidate recovers all 136 older losses. This stage preserves the recovery. Its unsampled warnings increase, as section 5 records. |
| Project Blue, `m111-5` | This stage recovers all 24 older losses. Its full report equals the `loop` report. Keep it as a control for limited-round discovery. |
| Arcade | New conflict `$02E37B@$E37B` is the `$85` operand of the true `JMP $E385` at `$E37A`. |
| Sports | Seven starts in the `$03A9FD-$03AA37` function are recovered. Eighty-four older losses remain, starting at `$03B86B@$B86B`. New conflicts remain at `$03CAF9@$CAF9`, `$03CB44@$CB44`, `$03EB53@$EB53`, `$03EB55@$EB55`, and `$03EB56@$EB56`. |

### Kirby investigation: 2026-10-29

Evidence is in `/tmp/retrodisasm-check/kirby-ownership-20261029/`. The source check verifies all 475 inputs against the interrupt-callback manifest. The frozen emulator check verifies all 250 recorded inputs. The restored supplement passes its checksum and all 1,231 file hashes. Do not infer that a terminal handle or scratch file from an earlier session still exists.

`run-input-diagnostic.py` completes with exit zero in 243.96 seconds. Both complete Coverage objects equal the `4bbf279` reports, including unsampled output. The static output reassembles exactly. This time describes a diagnostic, not a controlled performance comparison.

| Saved sample | Before: decoded / missing / conflicts | Diagnostic: decoded / missing / conflicts |
|---|---|---|
| Kirby 120 frames | 3,151 / 37 / 0 | 3,151 / 37 / 0 |
| Kirby 600 frames | 3,917 / 58 / 3 | 3,917 / 58 / 3 |

The runtime trace reaches physical `$07B44A` through `$CDA4`, `$D7A5`, `$D7AB`, and `$07B1C3`. The caller loads `$C3/$B1` from `$627E,X` and `$6290,X`. The helper stores these bytes at `$6038/$6039`, then jumps to `$B1C3`. That function calls `$B44A`. Trace this real callback path when investigating the three missing starts at `$B452-$B455`.

Both real `$AC7C` entries, physical `$068C7C` and `$06CC7C`, come from the script handler at `$D1EF`. It reads the two target bytes through `($1E),Y`, stores `$7C/$AC` at `$6038/$6039`, advances the script cursor, and calls `$D7AB` from `$D20C`. The two banks contain different instructions. At physical `$068C7F`, `BD 86 AC` is `LDA $AC86,X`; `$068C80` is its operand. At physical `$06CC7F`, `20 DD C8` is `JSR $C8DD`; `$06CC81` is its operand. The complete diagnostic runtime sample equals the saved 600-frame sample, including operand views.

The first static marks at both false starts come from `mark <- markFlow <- guess <- resolveBanks`. They have speculative kind 2. This proves the mark producer, but does not identify the earlier value loss that permitted the wrong-bank path. The output report lists the real `$AC7C` prefixes and all three older lost starts as data.

`widenCallInputs` also changes exact `$6038/$6039` values into partial values at `$D7AB`. The diagnostic records 284 such exact-pointer changes. It records no changed input with an exact `$AC7C` pointer at the traced entries. This does not prove that input joining causes these five failures. A pointer can be absent before the call, or the path can fail earlier. Do not exempt all indirect helpers or increase limits on this evidence alone.

Resume with `investigation-summary.json`, `inputs.log`, and `native.log`. The private overlays leave work keys and execution order intact. `run-input-diagnostic.py` and `run-native-diagnostic.py` record commands, terminal exits, and complete equality checks. Rebuild their binaries from the adjacent overlay JSON files and the frozen module file. Adapt absolute paths after a transfer. Then trace the script cursor before `$D1EF`, object-record inputs before `$CDA4`, and the predecessor work that reaches the false bank guesses. Require a failing behavior test before a production fix.

The checkpoint passes `GOWORK=off make lint test`, including race tests; the test gate uses valid cached results for unchanged source. `gate.log` and `gate-result.json` record the gate. The full ROM corpus is not repeated because production source is unchanged. Target 2 remains incomplete. Work pauses after this documentation commit at the user's request.

At `f94c108`, the Swords diagnostic also lacks the sampled prefix at physical `$06827C`, `$06827E`, `$068281`, `$068283`, `$068286`, and `$068287`; `$068289` is decoded. The one-start loss against the older baseline does not describe the complete missing path. The combined candidate recovers this drawing path and passes its sampled comparison, as section 5 records.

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

For new changes, compare against the latest completed reports in `swords-active-20261029/`, the 63 preceding `evidence-pilot` reports in `swords-20261028/`, and the accepted `319b2b0` baseline. A timeout supplies no current report. Keep the earlier `boundary-corpus`, `stream-corpus`, `record-corpus`, `2824580`, and `0b935e4` reports for feature comparisons. Use `59827e1` reports when investigating that checkpoint. A result can preserve the current HEAD but still retain its known regressions. Keep old reports immutable. If measurement rules change, regenerate both reports with the new rules and the same sample.

For new samples, the adapter command is `measure sample ROM SAMPLE FRAMES`. Keep the recorded frames, all opcode and operand locations, CPU views, and emulator source identity. New input scripts or frames can expose new code; they also change the sample and invalidate a direct comparison with the old one.

## 9. Development and measurement workflow

1. Select one failing location or one measured performance problem. Record the exact source, dependency, ROM checksum, sample, command, timeout, and expected result.
2. Inspect physical bytes, CPU mapping, and the instruction owner. Add diagnostics in a private source copy or overlay. Keep temporary logging out of production source.
3. Prove the cause with a small behavior test that fails before the fix. Cover the relevant mapper state, bank, RAM source, and rejection case. Avoid a test that only repeats the implementation.
4. Make one coherent fix. Preserve unknown values and source dependencies. Do not use arbitrary instruction or memory limits to hide a state-growth defect.
5. Format with `GOWORK=off go fmt ./...`. Run explicit focused packages, for example `GOWORK=off go test -count=1 -timeout=180s ./internal/arch/m6502 ./internal/disasm ./internal/pipeline`.
6. Build the native pilot adapter. Finish all build, test, lint, and profile jobs before timing. Use the same dependency and saved samples. The old correctness pilots used at most two native workers. Use one worker for a controlled performance comparison; report changed hardware and worker settings.
7. Check exact reassembly, strict comparison, warnings, unobserved code, and origins. Review the pilot cold output before the full corpus. Include a control ROM for a change to general parser rules; the broad conditional rule passed samples but added 281 Kirby warnings. Run the affected pilot cases first. Run the full 46-ROM/64-report corpus before declaring the quality phase complete.
8. Run `GOBIN="$CHECK/gate-bin" GOWORK=off make lint test` once when the coherent source change is ready. It runs both linters, installs into scratch, then runs race tests. Preserve the log and terminal exit code. A private candidate gate applies to the actual source only when all relevant hashes match.
9. Review the full working diff. Stage and commit only with user authorization. Inspect the full staged diff and verify the intended files. Preserve unrelated work. Use a concise lowercase package-prefixed subject and no attribution footer. Never push or commit dependency repositories without a separate request.
10. Update this plan with outcome, evidence, limits, and the next target. Keep required reports, samples, profiles, helper sources, and manifests in a durable transfer location. Remove obsolete scratch outputs only after checking that no job or next phase needs them.

Read and edit bounded file sections. Check each command result before dependent work. If a diagnostic result is truncated, read the missing part. In scripts, replace a function by its boundaries and review the resulting diff; broad text replacements previously changed the wrong block.

Use the tool's original execution handle to check a running job. A process list from another tool call can use a different PID namespace and omit that job. A missing PID in that list does not prove termination. Do not start a duplicate run or signal an unrelated process. Record terminal status before starting dependent work.

Report progress by acceptance conditions: reproduction, failing test, fix, focused checks, ROM pilots, full gate, corpus, and commit. Do not invent a phase percentage from elapsed time or source file count. Coverage percentage and work completion percentage are different measurements.

## 10. Next targets on the new PC

Current queue on 2026-11-05, measured against the fresh baseline in section 5:

1. **Unknown index parity in interleaved dispatchers.** Completed; see "Completed stage: interleaved index alignment" in section 5. Deathbots dispatches through `$938F` and `$AAD5` with an index from RAM. The low bit of the index is unknown.
2. **Word tables that a caller loads for a jump helper.** Completed; see "Completed stage: caller word tables" in section 5. Deathbots loads a high-byte-first table at `$AB61` with `iny` between the two loads, pushes A, and calls `$AB85`, which only executes `jmp ($FA)`.
3. **Interrupt vectors that point to a JMP instruction in RAM.** Completed; see "Completed stage: interrupt JMP opcode stores" in section 5. Trolls on Treasure Island and Dudes with Attitude store `$4C` at `$07FD` at reset and store the target word later in another function.
4. **Later targets.** The Trolls switch helper at `$EC00` is completed; see "Completed stage: inline switch helpers" in section 5. Trolls also calls a helper at `$E9B7` that pulls more than its own return address, so that its calls do not return. Deathbots has a two-level dispatch at `$AA7D` that reads the second word through `($FA),Y`. Also examine Stunt Kids, Micro Machines, Krazy Kreatures, and Anguna. Cosmic needs less analysis work. Mapper 232 needs an emulator pin with mapper 232 support before its samples can be made again.
5. **Plausibility probe after a branch.** Completed; see "Completed stage: plausibility probe order" in section 5. The probe shares one budget of 64 instructions between a branch target and the bytes after the branch. A long branch path can use the complete budget, so that the probe does not check the bytes after the branch. Battletoads-Double Dragon decodes a false start at bank 2 `$F664` for this reason; see "Completed stage: caller word tables" in section 5. Check the bytes after a branch before the branch target, or keep a part of the budget for them. Measure the change on the full corpus, because the probe affects all guessed banks.
6. **Far-call return bank.** Completed; see "Completed stage: far-call and jump helper inputs" in section 5. The false decode at Double Dare bank 4 `$A2E7` came from the bus-conflict state of a far call to bank 5.
7. **Calls that do not return.** Completed; see "Completed stage: wait loops after a stack pointer save" in section 5.
8. **Inline records after new far-call targets.** Micro Machines now reaches the far-call targets at bank 13 `$9209` and `$AD67`. Each target calls the inline stream reader at `$9B92`. The output decodes the inline bytes after these calls as code and adds three unofficial-instruction warnings at `$9213`, `$AD6A`, and `$AD6C`. Find why the analysis does not find the end of the stream at these two call sites.
9. **RAM copies of the bank register.** Swords and Runes III has a far-call helper at `$FA58` in all 16 banks. The helper saves the current bank from RAM `$45` in `$0517`, calls `$FA42` with Y = 2, calls `$8127`, and selects the bank from `$0517` again. The bank helper at `$FA42` writes its Y input to `$45` before the mapper write. When `$45` is unknown, the return bank is unknown, and the output does not decode bank 4 `$FA75` after the return. Code that runs in a known bank could supply the bits of such a copy from the current mapping. Every write to the RAM byte must agree with the mapper write. Measure a prototype on the full corpus, because a false copy changes return banks.
10. **Record tables that a multiplication loop addresses.** Anguna calculates an object record address as `$BDFF + 11 * type` with an `ADC #$0B` loop at `$ADA5`. The type comes from level data through `($68),Y`. The handler at `$C3A7` loads the word at record offset 6 and jumps through `$1C`. The exploration does not know the type, so it does not reach handlers such as `$C005` and `$BF1B`. All 90 missing sampled starts of Anguna are in bank 0 from `$BFD5` to `$C42A`, in the area of these handlers.
11. **Threaded script routines.** Completed; see "Completed stage: script interpreter tables" in section 5. Dizzy the Adventurer runs scripts that are lists of routine addresses. The interpreter in bank 5 loads each word through `($9B),Y` into `$28`, pushes the return address `$800D`, and jumps through `$28` at `$8037`. The table at `$803A` holds the start of each script. The script at `$80EE` lists the routines `$8B36`, `$9121`, `$9850`, `$9881`, and `$9CDB`. The output does not decode these routines. Find which script indexes the exploration does not know.
12. **Inline reader call sites outside the exploration.** Stunt Kids calls the 5-byte inline reader at `$E467` from 18 sites. The output decodes the inline bytes after the calls at `$CA50` and `$D2FC` as code. The cause is in the reader `$E36B`, which ends with the complementary pairs `bne $E44E; beq $E40B` at `$E458` and `$E463`. On a path that depends on a bank guess, the exploration does not use the flag result of the first branch. Thus it continues after the pair into the reader `$E467` in the same call frame. `$E467` pulls the return address that `$E36B` pushed, adds 5, and returns to `$CA53`. This continuation conflicts with the code at `$CA58`. Three variants fixed both call sites, with 4 more sampled starts and 1 less conflict. All three are rejected:
    - Use the pair on guessed paths and explore the bytes after the pair separately, with unknown registers. Swords and Runes lost the sampled start bank 13 `$E6D8`. Metroid, Kirby, and Linus added 18, 18, and 45 warnings outside the sample. Linus took 479 s instead of 307 s, Project Blue took 360 s instead of 168 s, and Cosmic Spacehead did not complete in 2,400 s.
    - Use the pair on guessed paths and do not explore the bytes after the pair. Swords and Runes lost the same start, and Kirby added 15 warnings.
    - Explore the bytes after the pair in the same call frame, but do not continue at the callers after a return on that path. Swords and Runes lost the same start. Linus added 45 warnings and took 575 s.

    In Swords and Runes, the third variant stops only six returns, at bank 4 `$8126`, bank 12 `$8174`, and bank 13 `$81B3` and `$81B7`. One of them supplied `$E6D2-$E6D8` in bank 13. The function `$808A` in bank 13 has the pairs `bne $80DB; beq $8115` at `$8155` and `bne $8163; beq $8115` at `$815F`. The real code at `$8159` follows the first pair, and the branches at `$813B` and `$814D` also go to it. Before a change to guessed pairs, find which stopped return supplied the start and why the other paths to that return do not supply it. The run times are not controlled measurements.

The older targets below are from the 2026-10-29 handoff. Their evidence paths are not on this PC.

0. **Entry-order, record-input, stream-loop, table-boundary, CPU bank-input, and interrupt-callback checkpoints completed.** Each final run has 45 exact ROMs and 63 reports without a new sampled regression against its preceding checkpoint. Cosmic remains incomplete. All full gates pass. Section 5 records output review and limits. Start from the latest source; do not repeat a stage from the older transfer document.

1. **Dizzy's fixed-sample recovery is complete.** The record-input, stream-loop, and table-boundary stages recover every missing start in both saved 600-frame samples. Later gameplay is unmeasured. Continue with target 2 and retain all these starts.
2. **Preserve instruction owners and missing inputs.** Swords now decodes all 2,064 starts in its saved sample. Resume the Kirby investigation in section 7; the callback paths and false mark producers are verified, but their causal connection remains unproved. Diagnose Kirby, Arcade, and Sports individually. `swords-active-20261029/next-sports-diagnostic.json` classifies Sports' 84 older lost CPU starts: 80 are data and 4 are instruction operands. The first loss, physical `$03B86B` at CPU `$B86B`, is data. Keep Project Blue and Ultimate Stuntman as controls. Use the exact conflict addresses and reports in section 7. Keep entry strength, decoded flow evidence, branch paths, and bank-helper effects separate.
3. **Reduce Cosmic and Linus analysis work through a measured algorithm change.** At `8917abb`, Linus completed in 575.84 seconds with one worker. The current two-worker run times out at 900 seconds. These are not controlled performance measurements. Start from the isolated retry result in section 5. Preserve sampled code and the GTROM gains. Rebuild the archived state-count diagnostic against the checkpoint. Compare fixed-duration state counts and a complete native run. A short profile cannot establish completion or whole-ROM speed. One unverified hypothesis is that a handler overwrites a discovered pointer before it uses the main-loop value. Measure such inputs before changing admission rules; a simple written-byte filter can lose read-before-write paths.
4. **Run the complete acceptance corpus.** All 46 ROMs must reassemble exactly. All 64 strict comparisons must pass against the accepted baseline, with review of unsampled output changes. Run the full lint/test gate on the exact final source. Commit the finished phase when authorized.
5. **Improve remaining mapper coverage.** Mapper 232 has the largest measured gap. GTROM callback/script initialization and low-coverage mapper 79 games also remain useful targets. Trace descriptor and script inputs before callback initializers; a prior alias-store-only experiment left all 116 observed initializer inputs unknown and changed no report.
6. **Update the emulator pin separately when suitable.** Verify published mapper 232 support, sample behavior, dependency tests, and checksum effects. Do not make the historical baseline depend on a moving local checkout.

Targets 1 and 2 share evidence rules. Target 3 can be investigated separately with the same source. Avoid combining several speculative mechanisms into one large unmeasured patch. A checkpoint commit is allowed when explicitly requested, but must identify remaining regressions as `59827e1` does.

For target 3, add diagnostics in private overlays. Start at `Disasm.analyzeMappings` in `internal/disasm/banks.go` for round duration and new entries. Use `mappingExplorer.results` in `internal/arch/m6502/banking.go` for seen locations, RAM locations, contexts, and pending work. Record pointer candidates in `banking_interrupt_pointer.go`. Keep the work keys and execution order unchanged. Do not call analysis helpers only to collect a count if those helpers change caches. First compare these counts, then change one measured source of excess work.

## 11. Archive index and limits

### Current supplement: `retrodisasm-kirby-investigation-20261029.tar.gz`

Create this supplement after the documentation commit with `kirby-ownership-20261029/export-stage-handoff.py`. Verify the bundle with that directory's `verify-stage-bundle.py`. The export retains the preceding supplement's evidence and fixed older archive. It replaces the source bundle and document, and adds the Kirby diagnostic sources, runners, reports, logs, input hashes, and summary. It excludes compiled tools and scratch assembly output. `handoff.json` identifies this documentation checkpoint and the unchanged production manifest. Check every file against `files-sha256.json` before use.

### Stage supplement: `retrodisasm-interrupt-callbacks-20261029.tar.gz`

Create this supplement after the current commit with `swords-active-20261029/export-stage-handoff.py`. Verify the source bundle first with that directory's `verify-stage-bundle.py`. The bundle must restore all 475 source inputs and this document in a new clone. `handoff.json` records the exact commit, manifests, gate log, and final corpus results. `files-sha256.json` verifies each included file.

The supplement includes current corrected reports, fixed samples, the isolated Linus result when complete, preceding `8917abb` reports, comparison sources, case lists, diagnostic sources, and the fixed older archive. Evidence is under `evidence/check/`. It excludes ROMs, wiki files, compiled tools, obsolete source patches, and earlier intermediate compressed reports. `previous-handoff.tar.gz` supplies the frozen emulator and the accepted baseline. Old absolute paths in commands and manifests must be adapted before tools run on the new PC.

### Stage supplement: `retrodisasm-bank-inputs-20261028.tar.gz`

The export script creates `source.bundle`, `bank-quality-resume.md`, `handoff.json`, and `files-sha256.json`. Evidence is under `evidence/check/`. Current reports and saved samples use the historical tag `evidence-pilot`, which also identifies the completed full run. The supplement includes comparison tools, case lists, manifests, gate logs, diagnostic source, and the fixed older archive as `previous-handoff.tar.gz`. It excludes ROMs, wiki files, compiled tools, and older intermediate compressed reports. Restore the older archive separately for its frozen emulator and accepted baseline. Verify all checksums before use.

### Fixed older archive: `retrodisasm-resume-20261028.tar.gz`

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

## 16. Files in the CPU bank-input stage

| Files | Role |
|---|---|
| `banking.go`, `banking_ram_inputs.go`, `banking_input_variants.go` | Request and retain CPU bank-helper inputs; integrate returned tables |
| `banking_cpu_bank_helper_test.go` | Check selectors, shadows, returned banks, and unknown inputs |
| `banking_returned_table.go`, `banking_returned_table_test.go` | Discover independent callbacks from used ROM word tables |
| `banking_data_pointer.go`, `banking_branch_paths.go`, `banking_jump_vectors.go`, `banking_data_pointer_bounds_test.go` | Keep physical word choices separate and release obsolete cache entries |
| `parser.go`, `speculative_flow_test.go` | Check a local loop before conditional fall-through past an inferred operand |
| `rts_table.go`, `rts_continuation_test.go` | Read table bytes without replacement of decoded owners |
| `internal/disasm/banks.go`, `banks_limited_test.go` | Admit another limited round from new primary or interrupt evidence |

The `banking_*`, architecture `parser.go`, and `rts_table.go` files are under `internal/arch/m6502/`. The disassembly tests are under `internal/disasm/`. This document is the stage handoff. The supplement keeps current reports and samples, manifests, comparisons, gate logs, helper sources, and diagnostic records. Older intermediate compressed reports and compiled prototypes are excluded. Keep the new source bundle and supplement with the fixed older archive until restore verification succeeds on the other PC.

## 17. Files in the interrupt-callback checkpoint

| File under `internal/arch/m6502/` | Role |
|---|---|
| `banking.go` | Cache all discovered pointer candidates for an interrupt entry and mapper state |
| `banking_interrupt_pointer.go` | Follow bounded branches, calls, and direct jumps; retain the call stack and RAM effects; replay observed pointer values |
| `banking_ram_interrupt.go` | Use the same pointer candidates after a copied RAM interrupt path |
| `banking_interrupt_pointer_test.go` | Update cache and unsupported-prefix tests |
| `banking_interrupt_control_flow_test.go` | Check branch paths, dispatcher calls, RAM regions, fresh interrupt inputs, return bytes, and stack-RAM invalidation |

This document records the results and transfer procedure. The change keeps the shared 16-instruction prefix limit. It does not follow a callee's normal return continuation. It retains every distinct candidate found within that budget. Preserve these constraints unless a new failing test and measurements justify a change. Keep the corrected source manifest, gate log, reports, fixed samples, comparator, and diagnostic source until the next checkpoint is verified. Compiled tools can be rebuilt and are not required for transfer.
