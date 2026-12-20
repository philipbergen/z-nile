## 2026-12-20, f0533, step
### Decided and why
- Fixed all 8 code/test findings from `final-review-001.md` (F2, F3, F4, F5, F7, F8, F9, F10) in commit `b54ba0688` on top layer `R0312/3/f0533` (including the reviewer's filled `trace.md`, which passes `./zn trace R0312 --check`).
- Posted the F1 owner-ruling citation comment on PR #1515 (`https://github.com/philipbergen/z-nile/pull/1515#issuecomment-7891053228`), citing `answered-1.md` and owner commit `03d65860025c9d6030f76484a8dcab83612b9506`, without editing `R0312/check.sh`.
- Recorded F1 (1-line `check.sh` sequestration waiver or `origin/main` update) and F6 (`f0533` E6 Tier 3 stop rule + `f0629` E4 + `f0628` E5 live-CLI probes skipped under `ZN_DISPATCH=1`) under `## Open to the human` in `R0312.md` without ruling on them. Did not launch round 2 yet to avoid spending another review round while F1 and F6 await owner rulings.

### Done and left
- Done: `f0628` 7/7 ACs PASS (`CLEAN_PATH ./zn check f0628`), `f0629` 6/6 ACs PASS (`CLEAN_PATH ./zn check f0629`), `f0533` AC1–AC6 and AC8–AC10 PASS (`CLEAN_PATH ./zn check f0533`), `f0533` AC7 `evalcases_test.go` 7/7 PASS in 23.310s (`RC=0`) under `pickman_signal_jail`, `./zn trace R0312 --check` (`ok: R0312`), `gofmt`/`go vet` clean, `final-refute-001.md` and `harvest.md` updated.
- Left: owner rules on F1 and F6 in `R0312.md` `## Open to the human` (and runs live probes if choosing that option for F6), then `./zn dispatch retry R0312` runs round 2 (`final-review-002`) to verify `b54ba0688` and close out. Note: `z-nile/check.sh --affected` also printed a macOS kernel warning (`data.kalloc.1024 holds 8593036 elements`, reboot due).

### Key files
- `z-nile/go/internal/cmd/dream/dream.go` (F2, F9, plus `toolInputRuntimeSupported` for `agy-cli` vs `"agy"`)
- `z-nile/go/internal/cmd/dream/eval.go` (F4: `fileAt` + `query.ParseGuesses`)
- `z-nile/go/internal/cmd/dream/schedule.go` (F5: `proc.RunBounded` 30s)
- `z-nile/go/internal/cmd/dream/audit_test.go`, `schedule_test.go` (new/updated unit tests)
- `z-nile/go/internal/eval/optimize.go`, `optimize_test.go` (F3 physical containment + `~`/`$`, F7 real fake-`Drive` tests)
- `z-nile/go/internal/cmd/eval/optimize.go`, `optimize_test.go`, `modes_test.go` (F7 16-case matrix + real dry-run/second-pass tests, F8 `CheckOptimizeDirs` ordering + `BatchBlobs`)
- `z-nile/go/internal/modelstep/final.go`, `toolcalls_test.go` (F10 sorted `cursor-cli` map keys)
- `.trackers/z-nile/rafts/active/R0312/final-refute-001.md`, `harvest.md`, `R0312.md`, `trace.md`

### Tried and failed
- `ProposerContaminated` initially checked `(!isInsideDir(cand, wsLogical) && !isInsideDir(cand, wsPhys)) || !isInsideDir(candPhys, wsPhys)`, which failed `f0629` AC3 and AC6 (read through a symlink to the workspace's parent); changed to `!isInsideDir(candPhys, wsPhys)` alone (after rejecting `~`/`$`), which passed `f0629` 6/6.
- `f0533` AC7 hit transient `git push` `error: unable to write file ./objects/...: No such file or directory` on varying subtests under `./zn check f0533`; the full `evalcases_test.go` passed 7/7 (`RC=0`) in 23.310s standalone under `pickman_signal_jail`.
- `z-nile/check.sh --affected` failed `TestHotListFallsBackInCleanDivergedLinkedWorktree` and `TestCollectHotParityWithCollect` under `ZN_TEST_POOL=on` (same pre-existing pool issue noted in `answered-1.md`); both passed under `ZN_TEST_POOL=off`.

## 2026-12-20, f0533, step
### Decided and why
- Checked `./zn work next R0312 --one`, which reported `R0312 layer 3 f0533: finish f0533` because commit `b54ba0688b` edited source files after `e20ebd64c1`, leaving `trace.md` stale (`row Commit, commit: table is stale`).
- Did not run `final-review-002` yet (avoids spending round 2 of 3 on an unfinished layer with a stale `trace.md`) and did not edit `z-nile/tests/lib/fence.luau` (repository guard outside `R0312` scope) or kill unrelated session PID `2760`.
- Wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0312/questions.md` (Q1 for the macOS zombie sweeper block, plus Q2/Q3 cross-referencing unruled F1 and F6 in `R0312.md` `## Open to the human`) and restored temp `watch.txt`/`results.txt` edits left by the failed `finish`.

### Done and left
- Done: verified `f0533 check.sh` 10/10 PASS (including AC7 without `CLEAN_PATH`) and `z-nile/check.sh --static` `GATE PASSED (static)` (all 95 Go packages green under `ZN_TEST_POOL=off`, `gofmt`/`go vet`/`stylua`/`selene`/`skills`/`doctor --parity` clean); confirmed root cause of exit `71` in `preflight scanning-loops` is defunct zombie PID `2815` (`Z+ <defunct>`, parent PID `2760` `agy --dangerously-skip-permissions`) returning `kill0(2815)=1 errno=0` inside macOS `sandbox-exec`.
- Left: clear zombie PID `2815` (close/restart PID `2760`, reboot, or land a `fence.luau` fix on `main`), rule on F1 and F6 in `R0312.md`, then run `ZN_TEST_POOL=off ./zn finish f0533`, refresh `trace.md` with `./zn trace R0312`, and launch `final-review-002` (`./zn dispatch zz-review R0312 --mode final`).

### Key files
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0312/questions.md` (Q1–Q3)
- `.trackers/z-nile/rafts/active/R0312/R0312.md` (existing unruled F1, F6 under `## Open to the human`)
- `z-nile/tests/lib/fence.luau` (lines 775–790: sweeper loop exits `71` on unreapable zombie)

### Tried and failed
- `./zn check R0312` (canceled after 300s while inside `go test` with default `ZN_TEST_POOL=on` competing with other worktrees `R0380`/`R0339`).
- `ZN_TEST_POOL=off ./zn finish f0533` (twice): both passed `f0533 check.sh` 10/10 (second run hit proof-cache) and `GATE PASSED (static)`, both failed `preflight scanning-loops` with `sweeper: processes keep appearing; this run is not clean` (even though `scanning-loops.spec.luau` passed `1 passed, 0 failed`).
- Standalone `ZN_TEST_POOL=off ../zn run --time 60 -- lune run tests/run -- tests/meta/scanning-loops.spec.luau` reproduced `rc=71` in 10s with `1 passed, 0 failed`; `sandbox-exec` probe confirmed `kill0(2815)=1 errno=0`.
