# Review 001: R0398 (final mode)
Inputs: `HEAD` `6076a94827` (code commit `fc751a98a9`, `git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0398/R0398.md`, `.trackers/z-nile/rafts/active/R0398/check.sh`, `.trackers/z-nile/issues/active/c0287/c0287.md`, `.trackers/z-nile/issues/active/c0287/check.sh`, `.trackers/z-nile/issues/active/c0287/acceptance/fakecli_dead_modes_test.go`, `.trackers/z-nile/issues/active/c0287/design-review-002.md`, `.trackers/z-nile/issues/active/c0287/harvest.md`, `z-nile/tests/lib/fakecli.luau`, `z-nile/tests/lib/fencerules.luau`, `z-nile/settings.toml`, `taste.md`, `z-nile/README.md`, `./zn capture c0287` (`8577a496d1`).

## Code mode checks
- **Correctness**: pass. `z-nile/tests/lib/fakecli.luau` removes exactly 24 lines (the 7 dead `case "$mode"` branches `late`, `orphan`, `waitreview`, `slowreview`, `waitplain`, `silenttool`, `quietreview` and their immediately preceding comment lines), leaving all 22 active modes unique and intact. Verified directly: `go test -count=1 -v ../../.trackers/z-nile/issues/active/c0287/acceptance/fakecli_dead_modes_test.go` (`TestC0287AC1_DeadModesRemovedAndNoCallers` PASS 0.15s, `TestC0287AC2_RemainingModesUniqueAndIntact` PASS 0.00s), `stylua --check tests/lib/fakecli.luau` (exit 0), `selene tests/lib/fakecli.luau` (0 errors, 0 warnings, 0 parse errors), `gofmt -l .trackers/z-nile/issues/active/c0287/acceptance/` (empty), `./zn check c0287` (pass), `z-nile/check.sh --project z-nile --affected` (`GATE PASSED (affected)`), `./zn promote-check R0398` (`promote-check OK`), and `git grep` across the repo outside `.trackers/`/`.cache/` confirms zero remaining callers.
- **Sequestration**: pass. `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/c0287/acceptance/watch.txt` (generated automatically by `./zn finish` via `z-nile/go/internal/watchmap/capture.go:109` and permitted by `trackerstate.IsWatchPassed`). Neither `check.sh` nor `acceptance/fakecli_dead_modes_test.go` was modified.
- **Weak tests**: pass. `fakecli_dead_modes_test.go` parses the actual `case "$mode" in` block of `z-nile/tests/lib/fakecli.luau`, scans `z-nile/tests/` and `z-nile/go/` for forbidden tokens and `fakecli.mode` calls, checks exact uniqueness of all 22 remaining modes, and verifies preserved anchors (`models`, `FAKE_DELAY`, `ghdir=`) and `c0279`-pinned snippets (`stop`, `cap`, `push`, `tool`). Deterministic, no wall-clock or randomness dependency.
- **Design adherence**: pass. Matches `c0287.md` Design (re-scoped under `Scope decision (user, 2026-12-21)`) line for line with zero deviations. `c0287` has a passing `design-review-002.md` (`Verdict: approve`), and its single low finding (stray draft note) was removed before execution.
- **Architecture rules**: pass. Pure 24-line deletion inside test helper `z-nile/tests/lib/fakecli.luau`; no new dependencies or module boundaries affected.
- **Performance**: pass. Pure deletion of 24 unused shell lines; no runtime or allocation overhead.
- **Repository safety**: pass. No guard, fence, hook, or signal/kill code touched; `fencerules.luau`'s `GH_CONFIG_DIR` allowlist entry for `fakecli.luau` remains valid; acceptance test is read-only.
- **Everything in the first round**: pass. Full diff (`git diff origin/main...HEAD`) and all 5 commits inspected.
- **Lessons**: pass. `./zn lessons fakecli watch.txt sequestration` returned none; `harvest.md` is complete and accurate.
- **Ruling line in the diff**: pass. No `shipped:` or `Ruled (user, ...)` lines added in the diff.
- **Bounded commands**: pass. No unbounded commands or background processes introduced.
- **Regressions and Overrides**: pass. `Overrides: none`; zero promoted acceptance specs under `tests/acceptance/` are modified in the diff, and `stop`/`cap`/`push`/`tool` bodies remain intact.
- **Mutants**: pass (skipped). `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish**: pass. Subsequent bookkeeping commits (`Verification log`, `trace-001 skeleton`) preserve the code commit `fc751a98a9` intact.
- **Evidence verification**: pass. All Verification log claims re-verified directly against live command output.
- **Code simplification**: pass. Minimal 24-line deletion; no unnecessary indirection or bloat.
- **Avoid list**: pass. `z-nile/README.md` `## Avoid / Tried & rejected` has one entry (`2026-11-23, f0437 G40`), not applicable.
- **Taste**: pass. Complies with `taste.md` (Go acceptance test for z-nile tooling; no invented scope).

## Judged criteria (final mode)
(none)

Verdict: approve
