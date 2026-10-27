# Banked NES disassembly: resume plan

## 1. Read this first

Status: paused at the user's request after commit `59827e1282a6645de69331bbcb140ea3db65c7e8` on branch `bank-views-emulation`. This document records the state on 2026-10-27. Documentation preparation does not resume implementation.

The objective is to improve static disassembly of NES ROMs that change PRG banks. Keep exact reassembly. Use execution samples to measure the result. A sample must not become a static-analysis hint unless the run is explicitly marked as hinted.

The last commit is a checkpoint of unfinished work. It contains all 83 pending Go files: 4,153 added lines and 217 removed lines. `GOWORK=off make lint test` passed on the exact source, including race tests. All 476 source input hashes and index blobs were checked. The working tree was clean after the commit. Nothing was pushed. This document is a later, uncommitted addition.

Known ROM quality regressions remain. Do not report the checkpoint as a completed quality phase. Do not use the older coverage percentages below as measurements of `59827e1`.

The separate transfer archive is `/tmp/retrodisasm-resume-59827e1.tar.gz`. Copy it before the old PC or `/tmp` is cleared. It contains this document, a Git bundle, fixed execution samples in the baseline reports, current pilot reports, tool sources, selected diagnostic source copies, profiles, and raw investigation records. ROM files, compiled tools, and the local wiki copy are excluded.

## 2. Start on another PC

1. Copy the transfer archive. Check its SHA-256 against the adjacent `.sha256` file. Extract it into a scratch directory.
2. Clone its `retrodisasm.bundle` with branch `bank-views-emulation`, or transfer that branch through your normal Git workflow. All checkpoint commits are in the bundle. No push is required.
3. Copy `HANDOFF.md` from the archive into `docs/bank-quality-resume.md` in the new checkout. The Git bundle does not contain this later document.
4. Read `AGENTS.md` and its applicable `.claude` guidance. The old absolute guidance path can differ on the new PC. The shared source was `code.cornel.contact/ai/aidotfiles`.
5. Check `git status --short`, `git rev-parse HEAD`, and `go.mod`. Preserve any new local changes. Do not reset, restore, stash, clean, or overwrite work.
6. Install the tool versions below. Restore the ROM corpus separately under `internal/testroms/nes`. Use the PRG checksums in the saved reports to verify the ROMs.
7. Read sections 5, 8, and 9. Reproduce one failing comparison before a source change. The first suggested target is the missing Dizzy entry.

Example, with paths selected for the new PC:

```sh
tar -xzf /path/to/retrodisasm-resume-59827e1.tar.gz -C /path/to/scratch
git clone -b bank-views-emulation /path/to/scratch/retrodisasm-resume-59827e1/retrodisasm.bundle /path/to/retrodisasm
```

The archive uses relative paths in `cases.json`. `baseline` names a report at `319b2b0`; `current` names a pilot report at `59827e1` when one exists. Each entry records the ROM path, sample frame count, and PRG checksum. The original files under `artifacts/` retain old absolute paths for provenance. Do not run an old runner without adapting those paths.

The large `latest-state.json` and `current-goal-progress.json` are investigation history. Their old top-level `head`, `goal`, and `activeJob` fields can be stale. The `committedCheckpoint59827e1` section and this document describe the final checkpoint. There are no live jobs to resume on the old PC.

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

`docs/work-branch-changes.md` is a separate merge extraction plan fixed at `7a69872` on 2026-10-24. Its 21 parts are not the current quality work queue. Do not silently treat its old source commit or dependency pin as current.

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

## 7. Remaining failures and diagnostic entry points

| Case | Evidence to start from |
|---|---|
| Dizzy | Physical `$0007E4`, CPU `$87E4`, bank 0 is never marked or queued in the new analysis. The known-bank direct plausibility probe passes. This is missing discovery, not a proven decoder rejection. |
| Kirby 600 | Lost starts: `$07B452@$B452` (`AND #$18`), `$07B454@$B454` and `$07B455@$B455` (`LSR`). New conflicts: `$068C80@$AC80`, `$06CC81@$AC81`. |
| The Incident | Lost `RTS` at `$012097@$A097`. New false owner starts at `$012096@$A096` as `A1 60`, within the true preceding `JMP $A13C` at `$012094`. Nearby bytes: `00 C9 03 F0 04 4C 3C A1 60 AD 87 01 C9 91 90 23`. |
| Swords and Runes | Lost `RTS` at `$068286@$8286`. New conflict `$06004D@$804D`. Nearby bytes: `8D 07 20 A9 00 8D 07 20 60 A9 00 8D 07 20 A9 D6`. |
| Arcade | New conflict `$02E37B@$E37B` is the `$85` operand of the true `JMP $E385` at `$E37A`. |
| Sports | First lost function starts at `$03A9FD@$A9FD` with `LDA $04F2`. New conflicts: `$03CAF9@$CAF9`, `$03CB44@$CB44`, `$03EB53@$EB53`, `$03EB55@$EB55`, `$03EB56@$EB56`. |

For Dizzy, the old `319b2b0` diagnostic first marks `$87E4` through `mark <- markFlow <- guess <- resolveBanks <- resolve <- step <- explore`. It is a root context with an unknown-bank guess. It comes from a later set of exploration hints, then becomes a retained speculative entry. There is no direct JMP/JSR operand `$87E4` in bank 0. The preceding bank-0 instruction at `$87E1` is `JMP $879B`.

The next useful diagnostic is to trace which parser entry produced that old root hint, then find why it is absent now. The old log filter searched for unresolved `ROM=0`, but `Mapper.Resolve` can return `-1`. Correct the diagnostic filter before drawing a conclusion. Do not weaken the target probe: the direct known-bank probe already passes.

Other hypotheses remain unverified: marking nonexecuted fall-through entries, scanning conditional bank helpers more precisely, batching function dependency requests, and broader interrupt RAM effects. Keep them separate from verified causes. Earlier eager-RAM, broad confidence, return-stop, and origin experiments could pass unit tests and exact reassembly while failing strict ROM comparisons. Inspect the archived history before repeating those experiments.

## 8. Reproduce a saved comparison

The archive has two source tools under `artifacts/`:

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

To evaluate a source change, compare both against `59827e1` and the accepted `319b2b0` baseline. A result can preserve the checkpoint but still retain its known regressions. Keep old reports immutable. If the measurement rules change, regenerate both reports with the new rules and the same sample.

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

## 10. Next targets after the user resumes

1. **Restore Dizzy discovery.** Trace the old `$87E4` root hint across parser and exploration rounds. Add a generic regression. Recover all 58 lost starts without new conflicts or losses in Deathbots and Bee 52.
2. **Preserve instruction owners.** Diagnose Incident, Swords, Kirby, Arcade, and Sports individually. Use the exact conflict addresses in section 7. Keep entry strength, decoded flow evidence, branch paths, and bank-helper effects separate. Do not assume all five failures share one cause.
3. **Bound Cosmic work through a measured algorithm change.** Rebuild the archived census against the checkpoint. Compare fixed-duration state counts and a complete native run. The 30-second profile alone cannot establish completion or whole-ROM speed.
4. **Run the complete acceptance corpus.** All 46 ROMs must reassemble exactly. All 64 strict comparisons must pass against the accepted baseline, with review of unsampled output changes. Run the full lint/test gate on the exact final source. Commit the finished phase when authorized.
5. **Improve remaining mapper coverage.** Mapper 232 has the largest measured gap. GTROM callback/script initialization and low-coverage mapper 79 games also remain useful targets. Trace descriptor and script inputs before callback initializers; a prior alias-store-only experiment left all 116 observed initializer inputs unknown and changed no report.
6. **Update the emulator pin separately when suitable.** Verify published mapper 232 support, sample behavior, dependency tests, and checksum effects. Do not make the historical baseline depend on a moving local checkout.

Targets 1 and 2 share evidence rules. Target 3 can be investigated separately with the same source. Avoid combining several speculative mechanisms into one large unmeasured patch. A checkpoint commit is allowed when explicitly requested, but must identify remaining regressions as `59827e1` does.

## 11. Archive index and limits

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
