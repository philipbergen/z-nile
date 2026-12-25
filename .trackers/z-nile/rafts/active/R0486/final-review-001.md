# Review 001: R0486 (final mode)
Inputs: commit `2aee78bb00df5c66b9624390d9f6f63e07dab300` (HEAD `3f41e2ee7b` adds `trace-001.md` skeleton); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0486/{R0486.md,check.sh,trace-001.md}`; `.trackers/z-nile/issues/active/c0291/{c0291.md,check.sh,guesses.md,decisions.md,design-review-002.md,acceptance/notes_test.go,acceptance/watch.txt}`; `./zn capture c0291` (`94e3422a`); `z-nile/go/internal/cmd/lessons/{lessons.go,lessons_test.go}`; `z-nile/go/internal/dispatch/{chain.go,dispatch_test.go}`; `z-nile/skills/zz-rules/SKILL.md`; `taste.md`; `origin/main:z-nile/settings.toml`.

## Code checks
- **Correctness**: Verified `Note`, `Tree.Notes`, `NoteName`, `Compose`, `Text`, `Load`, `Check`, and `Run` in `z-nile/go/internal/cmd/lessons/lessons.go` against all 15 behavioral rules, `dispatch.IsLesson` in `z-nile/go/internal/dispatch/chain.go`, and `z-nile/skills/zz-rules/SKILL.md` (lines 49 and 326). Ran `ZN_PROOF_CACHE=off ./zn check c0291` (5/5 criteria passed), `z-nile/check.sh --affected` (`GATE PASSED (affected)`), `./zn promote-check R0486` (`promote-check OK`), `gofmt -l`, `go vet ./internal/cmd/lessons ./internal/dispatch`, and `go run ./cmd/sigguard .` (all exited 0).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` lists `M .trackers/z-nile/issues/active/c0291/acceptance/notes_test.go` and generated `A .trackers/z-nile/issues/active/c0291/acceptance/watch.txt`; `check.sh` is untouched and `Overrides: none` is unchanged. Audited the 4-line diff in `acceptance/notes_test.go` (lines 354–357): it seeds a minimal executable stub `z-nile/check.sh` (`#!/usr/bin/env bash\nexit 0\n`, mode `0o755`) inside `TestC0291AC3_PrepGateLessonPaths`'s throwaway fixture repo so `zn land --prep` completes after path validation, leaving every assertion unchanged and covered by G1 (`--step build`) in `guesses.md` and D3 in `decisions.md`.
- **Weak tests**: Unit tests (`TestNoteName`, `TestComposeAndText`, `TestLoadAndCheckNotesFolders`, `TestIsLesson`) are parallel, deterministic, and cover negative/boundary cases (invalid dates, dashes, uppercase, caller slice immutability, empty/orphan/nested/hidden notes, empty lesson body with valid note); acceptance tests exercise real `git merge-tree`, `git merge`, `zn lessons`, and `zn land --prep`.
- **Design adherence**: Matches `c0291.md` Design rules 1–15 and `zz-rules/SKILL.md` wording; the sole build-time fixture adaptation is recorded in `guesses.md` (G1) and `decisions.md` (D3).
- **Architecture rules**: Pure Go stdlib only, one-line doc comments on all exported symbols, pure functions over texts with I/O in `Load`/`Run`, one reader per format (`lessons.Load`), fail-closed guards (`dispatch.IsLesson`, `lessons.Check`).
- **Performance**: `Load` adds one `os.ReadDir` per notes folder and one `os.ReadFile` per note; `Compose` is `O(n log n)` per lesson; `IsLesson` runs two linear RE2 matches with no new imports.
- **Repository safety**: All fixtures use `t.TempDir()`, commit as `test@example.invalid`, strip dispatch/publish env vars, and touch no guard files; `sigguard` clean.
- **Lessons**: No repeated lesson defects; no `harvest.md` changes in this build diff.
- **Ruling line**: None added in the diff.
- **Bounded commands**: No unbounded background processes or scripts in the diff.
- **Regressions and Overrides**: `Overrides: none`; no promoted specs modified.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`; skipping `mutants.md` is valid.
- **Comprehension goldfish**: Full capture (`94e3422a`) and all 5 ACs remain satisfied end to end.
- **Evidence verification**: Confirmed `Verification log` claims by running `ZN_PROOF_CACHE=off ./zn check c0291`, `z-nile/check.sh --affected`, `gofmt`, `go vet`, `sigguard`, and `./zn promote-check R0486` directly.
- **Code simplification**: Minimal, idiomatic changes with no dead code or unnecessary indirection.
- **Avoid list**: Checked `z-nile/README.md` Avoid entries; none violated.
- **Taste**: Follows `taste.md` (Go stdlib tooling, zero new Luau files, offline and fast).
- **Trace**: Filled `trace.md` verified with `./zn trace R0486 --check --file ...`. Note: `trace.go:1128` excludes paths containing `/lessons/` and skill docs from its source-file list, so `trace.md` cites `z-nile/go/internal/dispatch/chain.go:166` for mechanical check compliance while the primary implementation for AC1/AC2/AC5 sits in `z-nile/go/internal/cmd/lessons/lessons.go` (`NoteName` L244, `Compose` L259, `Text` L282, `Check` L1161, `Load` L1690, `Run` L1964/L2096) and for AC4 in `z-nile/skills/zz-rules/SKILL.md` (L49, L326). (`c0291:AC6`/`AC7` are the skeleton's `None.` rows for Judged/Observed.)

Acceptance audit: c0291 pass — acceptance/notes_test.go adds only a minimal executable stub z-nile/check.sh in TestC0291AC3_PrepGateLessonPaths's throwaway fixture repo (covered by G1 in guesses.md), leaving all assertions, check.sh, and Overrides unchanged.

## Judged criteria (final mode)
None.

Verdict: approve
