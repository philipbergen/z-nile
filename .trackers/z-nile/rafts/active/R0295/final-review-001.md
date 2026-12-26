# Review 001: R0295 (final mode)
Inputs: commit a62f3217d605307939a0f892ceb3362dbcd8413b (HEAD a62b582327ad6600b8d0aa582e8a6a8bcea68ada), git diff origin/main...HEAD, .trackers/z-nile/issues/active/d0535/{d0535.md,check.sh,guesses.md,decisions.md,explainer.html,acceptance/d0535_test.go}, .trackers/z-nile/rafts/active/R0295/R0295.md, trace.md

### F1 [high] Child spec workers leak duplicate `failed: <file>` lines into mid-run stdout
Where: `z-nile/tests/run.luau:1612-1615`
Evidence: `workerArgs` (`z-nile/tests/run.luau:1164`) invokes each concurrent or serial-exempt worker with `--jobs 1 --report-seconds` (so `reportSeconds = true` and `parsed.cacheChild = false`). Therefore `suppressSummary` (`parsed.cacheChild and not reportSeconds`, line 1099) is `false` inside every worker process. Because `printFailed(files, serialFailed)` at line 1613 is gated only by `if not suppressSummary then` (unlike `copiedLine()` at line 1609, which checks `if not reportSeconds then`), every failing worker prints `failed: <file>` immediately before its `0 passed, 1 failed, 1 spec files` line. `splitOutcome` (`z-nile/tests/run.luau:1230-1249`) strips only `seconds ...` and the final summary line, so `runConcurrently` (`report`, line 1322), the serial exempt-child path (line 1506), and `runCacheOrchestrator` (which forwards `--cache-child` stdout) all emit `failed: <file>` mid-stdout right before `FAIL <file>: 0 passed, 1 failed` and `slowest:`, and then emit `failed: <file>` a second time before the final summary. Observed with `PICKMAN_JOBS="" ZN_SPEC_CACHE=off ZN_LUAU_SPECS=run lune run tests/run -- --jobs 2 .cache/d0535-rev/a.spec.luau .cache/d0535-rev/b.spec.luau`:
```
FAIL .cache/d0535-rev/b.spec.luau :: c
     .../b.spec:1: boom
failed: .cache/d0535-rev/b.spec.luau
FAIL .cache/d0535-rev/b.spec.luau: 0 passed, 1 failed
slowest: .cache/d0535-rev/a.spec.luau 0.0s, .cache/d0535-rev/b.spec.luau 0.0s
failed: .cache/d0535-rev/b.spec.luau
1 passed, 1 failed, 2 spec files
```
Critique: AC3 requires printing `failed: <spec file>` for each failed or unloadable spec file on the lines immediately before the summary; duplicating `failed: <file>` inside every failing worker's body violates that contract and injects unexpected lines before `FAIL <file>: ...` in concurrent, cache-orchestrator, and serial-exempt runs. `TestD0535AC3_RunnerFailedRecap` only inspects the last three lines of stdout, so it did not catch the earlier leaked lines. The author will be tempted to strip `^failed: ` lines inside `splitOutcome`.
Consequences: Stripping `^failed: ` inside `splitOutcome` would silently swallow any legitimate spec output starting with `failed: `, and would still leave the worker doing unnecessary work whenever a worker is invoked directly with `--report-seconds`. Guarding `printFailed` in the serial loop with `if not reportSeconds then` matches `copiedLine()` (line 1609) cleanly: top-level serial runs (`--jobs 1` or single-file runs without `--report-seconds`) have `reportSeconds == false` and `suppressSummary == false`, so they still print `failed: <file>` once immediately before the summary; workers (`--report-seconds`) print none and let their parent (`runConcurrently`, `runCacheOrchestrator`, or the serial exempt-child loop) print the recap once immediately before the final summary. A worker that crashes before printing a summary is already recorded in `failedFiles[o.file]` / `serialFailed[file]` via the `else` branch.
Recommendation: In `z-nile/tests/run.luau:1612-1615`, guard `printFailed(files, serialFailed)` with `if not reportSeconds then` (inside `if not suppressSummary then`), so child workers never emit `failed: <file>` while top-level serial runs still do. Do not edit sequestered `acceptance/d0535_test.go`; verify with a bounded run of `lune run tests/run -- --jobs 2` (and `--jobs 1`) that `failed: <file>` appears exactly once per failing/unloadable spec file, only on the lines immediately before the summary (zero occurrences before `FAIL <file>:` or `slowest:`), and record the observed output in the Verification log.
Erred: zz-execute
Upstream: z-design

## Code & design checks summary
- **Correctness**: Fix 1 (`deliveryutil.DoneGateArgs`, `done.go:883`, `deliveryutil_test.go`) and Fix 3 (`zz-execute/SKILL.md:93`, `zz-test/SKILL.md:198`) are correct and preserve `f0619` merge-train `--base mergedOnto` isolation and `d0331`/`c0191` doc pins. Fix 2 (`z-nile/tests/run.luau:1613`) has F1 above. Ran `bash z-nile/check.sh --affected` (`GATE PASSED (affected)` in 301.6s, all Go packages and static stages green) and `ZN_PROOF_CACHE=off ./zn check d0535` (AC1, AC3, AC4, AC5 passed; AC2 hit transient 30s wall-clock contention on `perl` CPU burn under heavy host load — pre-landed `f0647` code is untouched by this diff).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/z-nile/issues/active/d0535/acceptance/watch.txt` (auto-written by `./zn finish` and exempt). `check.sh` and `acceptance/d0535_test.go` are unchanged.
- **Weak tests**: `TestD0535AC3_RunnerFailedRecap` only asserts the last 3 lines of stdout and missed F1's mid-output worker leak (covered in F1 without asking to edit sequestered files). `TestDoneGateArgs` and `TestD0535AC1_DoneOwnDiff` are solid.
- **Design adherence & unreviewed design (`d0535`, `risk: normal`)**: Scope matches `./zn capture d0535` and the 2026-12-06 user ruling; `guesses.md` (`G1`–`G10`), `decisions.md` (`D1`–`D4`), Producer/Consumer/Lifecycle Matrix, E7 stub-fixture sanity check, and `explainer.html` (`./zn explain d0535` ok) are complete. Design's misstatement in Fix 2 / R5 that workers set `suppressSummary` caused F1. Risk level `normal` is appropriate (no `Level:` raise).
- **Architecture, Performance, Repository safety, Bounded commands, Overrides, Mutants, Ruling lines, Avoid list, Taste, Trace**: All pass (`Overrides: none` since `c0539` landed; `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`; `zn trace R0295 --check` passed `ok: R0295`; no guard weakened, no Avoid or `taste.md` violations).

## Judged criteria (final mode)
none

Verdict: changes
