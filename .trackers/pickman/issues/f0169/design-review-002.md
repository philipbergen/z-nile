# Design Review 002 — f0169: Live paid play publish

## Scope & verification

Reviewed the round-2 update in `.worktree/prep-live-paid-play-publish` (`e0c63f09c`) against `design-review-001.md`, `design-refute-001.md`, `pickman/.tracker/issues/f0169/f0169.md`, `pickman/.tracker/issues/f0169/check.sh`, `pickman/.tracker/issues/f0169/acceptance/{live,runtime,workflow}.spec.luau`, `pickman/.tracker/issues/f0169/experiments/{prototype.patch,mutants.py}`, and `pickman/.tracker/issues/f0169/harvest.md`.

### Round-1 finding verification

- **F1 (Verified fixed)**: `pickman/scripts/lib/live.luau` now exposes dependency-injected `Live.deploy(env, deps)` and `Live.runtime(env, args, deps)` drivers wrapped by `deploy-live.luau` and `runtime-test-live.luau`, cleans up the `mktemp -d` directory on both success and failure (`pcall` + `deps.removeDir(tmp)`), and `acceptance/live.spec.luau:117-299` tests unconfigured skip, build-all-before-publish, `$GITHUB_OUTPUT`, temp cleanup, and runtime directory selection (`tests/runtime` + `tests/runtime/live` vs `--lobby` `tests/runtime/lobby` + `tests/runtime/live`). Mutants `D1` and `D2` verify both paths.
- **F2 (Verified fixed)**: `acceptance/live.spec.luau:25-31,84-115` now tests `> 2^53 - 1`, non-digit (`"12.5"`), and API-key redaction (`expectRefusedNoSecret`), and `f0169.md:131-150` + `experiments/mutants.py:61-98` cover all 16 rules and mutants (`L1`–`L8`, `D1`–`D2`, `R1`–`R5`, `W1`, 16/16 killed on assertions).
- **F3 (Verified fixed)**: `f0169.md:36-43` includes `### Decided with the user (guesses)` (`G1`–`G3`) and `### Existing work` quoting `c0210` and stating how `f0169` orders against `c0210`, `f0209`, `f0187`, and `c0188`. `harvest.md` records all three lesson entries.

## Findings

No findings.

Verdict: approve
