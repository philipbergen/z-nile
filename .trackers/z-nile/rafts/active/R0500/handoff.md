## 2026-12-26, c0372, step
### Decided and why
- Built `publish` (100 commands in `nativeGoCommands`, up from 99 on `origin/main`) and `land.RunAlias` in `z-nile/go/internal/cmd/land/land.go` (`env.Normalized()`, stderr notice, delegates to `Run`).
- Aligned 6 pre-existing stale pins exposed when `c0372`'s `Overrides:` unsuspended `c0117/docs.spec.luau:161` and `c0522/new-status-close.spec.luau:136,236,292,297,323`; recorded `G4` then `G5` (immutable pushed `G4` kept) and `D2`/`D3`, refreshed `explainer.html` to contract `efa1e8cb6f9d`.
- Fixed `final-review-001` F1 (part 1: 17 non-alias Go literals back to bare `zn publish`), F2 (`fanout_run.go`, `fanout.go`, `stateutil/render.go`, `cachepaths.luau:349`, 4 `land`/`staged` warnings; kept `scope.go:145` for `c0324`), F3 (14 remaining doc/skill lines), and F4 (`G5`/`D3` + `explainer.html`).
- Stopped at `questions.md` Q1 and `## Open to the human` F1 because `land.go:108` (`'./zn land' is now './zn publish'`) directly conflicts between sequestered `c0372/acceptance/nomenclature_test.go:371` and unlisted promoted `c0734/go_output_sweep_test.go`.
### Done and left
- Done: layer `R0500/1/c0372` built and finished (`5/5` ACs PASS), `R0500/check.sh` 3/3 PASS, `final-review-001.md` committed (`gemini-4-neon-high`, `Verdict: changes`), fixes committed at `aecf4d0c5`, `final-refute-001.md`, `harvest.md`, `R0500.md` `## Open to the human`, and `questions.md` Q1 written.
- Left: owner ruling on Q1 (`land.go:108` bare `zn` vs overriding `c0734/go_output_sweep_test.go`), applying the ruled side, updating `trace.md`, re-finishing/running round 2 final review, owner re-approval (`G4`/`G5`), and `./zn done R0500`.
### Key files
- `z-nile/go/internal/cmd/land/land.go` (line 108 alias notice)
- `.trackers/z-nile/issues/active/c0372/acceptance/nomenclature_test.go` (line 371 `./zn publish` pin)
- `z-nile/tests/acceptance/c0734/go_output_sweep_test.go` (`TestC0734AC3_GoOutputLiteralsHaveNoSlashZn`)
- `.trackers/z-nile/rafts/active/R0500/{R0500.md,final-review-001.md,final-refute-001.md,harvest.md,trace-001.md}`
- `.trackers/z-nile/issues/active/c0372/{c0372.md,guesses.md,decisions.md,explainer.html}`
### Tried and failed
- none

## 2026-12-26, c0372, step
### Decided and why
- Owner ruled Option A (2026-12-26, recorded on `R0500.md` `## Open to the human` F1): use pure bare `zn` in `land.go:108` (`note: 'zn land' is now 'zn publish' (alias kept for compatibility)`) with zero exceptions to `c0734/go_output_sweep_test.go`.
### Done and left
- Left:
  1. Update `land.go:108`, `wave_b3_test.go`, `land_test.go`, the 6 `golden-land__*.txt` twins, `c0372.md` rule 5, and `acceptance/nomenclature_test.go:371` (record build guess `G6` in `guesses.md`) to pure bare `zn land` / `zn publish`.
  2. Sync/merge cleanly onto current `origin/main` (post-`R0494`/`f0704`), refresh `c0372/explainer.html` to pass `./zn explain c0372`, and verify `commands.go` command count tests (`commands_test.go`, `gostatus_test.go`) match current `main`.
  3. Re-run `GOFLAGS=-p=2 ./zn finish c0372`, refresh `trace.md`, run `final-review-002` (with `Acceptance audit: c0372 pass` covering `G6`), push `origin R0500/1/c0372`, and run `./zn done R0500 --stage`.
### Key files
- `z-nile/go/internal/cmd/land/land.go`, `.trackers/z-nile/issues/active/c0372/acceptance/nomenclature_test.go`, `.trackers/z-nile/rafts/active/R0500/R0500.md`
### Tried and failed
- none

## 2026-12-27, c0372, step
### Decided and why
- Applied owner Option A ruling (`R0500.md` `## Open to the human` F1): changed `land.go:108`, `wave_b3_test.go:25`, `land_test.go:615`, all 12 `golden-land__*.txt` twins, `c0372.md` (rule 5 and lines 68, 130), and `acceptance/nomenclature_test.go:428` (corrected citation: line 371 checks `AGENTS.md` docs and stayed unchanged) to pure bare `zn land` / `zn publish`; recorded `G6` in `guesses.md` and `D4` in `decisions.md`.
- Merged `origin/main` (`77122ce9ac`, post-`R0494`/`f0704`) at `f64ad678d`, resolving 7 conflicts (`AGENTS.md`, `commands_test.go` 102, `gostatus_test.go` 102, `z-idea/SKILL.md`, `zz-arch/SKILL.md`, `zz-rules/SKILL.md`, `c0117/docs.spec.luau`) keeping both intents, and updated 2 new `./zn land` lines (`AGENTS.md:17`, `z-nile/skills/zz-test/SKILL.md:183`) to `./zn publish`.
- Refreshed `explainer.html` to contract `e72e317b108aaa2c5c6160f3a7d4e4cd4be1c58bd7ff711adec4f90a93f02e5c` with Choice 3 (`G6`).
- Stopped at `questions.md` Q1 because `./zn finish c0372` fails on `preflight c0193-tree` inside this worker's macOS outer sandbox (`fence.luau:1078,1460` cannot nest `sandbox-exec` and skips the `znlive` pool when `_pickman_signal_jail_outer_confined` is true). Did not bypass or edit guards.
### Done and left
- Done (all green): `./zn explain c0372` (ok), `./zn guesses c0372 --check` (ok), `./zn decision check c0372` (4 decisions ok), `./zn skills --check` (31 skills ok), `./zn check c0372` (5/5 PASS), `./zn check c0734` (3/4 PASS; `AC3` no longer flags `land.go:108`, only pre-existing `readycheck.go:33`), `GOFLAGS=-p=2 bash "$(./zn find R0500)/check.sh"` (3/3 PASS, 5m38s), and `./zn finish c0372`'s static + `gofmt` + `go vet` + all Go package tests (`GATE PASSED (static)`, 201.2s). Restored `watch.txt` and `results.txt` left by the aborted `finish`.
- Left: run `GOFLAGS=-p=2 ./zn finish c0372` outside this outer macOS sandbox (or retry dispatch on a non-outer-sandboxed CLI), refresh `trace.md`, run `final-review-002` (with `Acceptance audit: c0372 pass` covering `G6`), push `origin R0500/1/c0372`, run `./zn done R0500 --stage`, and await owner re-approval (`c0372` changed `design` and `guesses`).
### Key files
- `z-nile/go/internal/cmd/land/land.go`, `.trackers/z-nile/issues/active/c0372/acceptance/nomenclature_test.go`, `.trackers/z-nile/issues/active/c0372/{c0372.md,guesses.md,decisions.md,explainer.html}`
- `z-nile/tests/lib/fence.luau` (lines 1078, 1369, 1460), `z-nile/go/internal/cmd/preflight/preflight.go` (line 34)
### Tried and failed
- `GOFLAGS=-p=2 ./zn finish c0372` inside the headless `agy` macOS outer sandbox: static gate and all Go packages passed (201.2s), then failed at `preflight c0193-tree` with `cannot jail this run (already inside a sandbox, and macOS can't nest them)...` (`fence.luau:1078,1460`).
