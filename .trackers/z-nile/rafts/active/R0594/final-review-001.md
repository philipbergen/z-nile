# Review 001: R0594 (final mode)
Inputs: 3a33b326df217f2bd9187eab2bb4353b56b7afe2 (code), af434cd99f6cf536018cb1a78691295752a44604 (HEAD), .trackers/z-nile/rafts/active/R0594/R0594.md, .trackers/z-nile/issues/active/d0854/d0854.md, .trackers/z-nile/issues/active/d0854/check.sh, .trackers/z-nile/issues/active/d0854/acceptance/questions_stale_test.go, git diff origin/main...HEAD

No findings.

## Design audit (d0854 — normal, no design-review-NNN.md)
- **Scope fidelity**: Compared against capture `8c58f6e30403a7ddab8a0c8c5292982875a80edd` (`zn capture d0854`). All three captured outcomes (deleted/missing dispatch items, empty backlog rafts, and already-ruled `## Open to the human` bullets) have matching Design sections and Checked acceptance criteria (`AC1`–`AC3`). `idea-review-001` F1 was ruled by the user (`Ruled (user, 2026-12-30)`).
- **Rules & mutants**: `## Test plan` carries `Mutants: mutants.md` and each of the three Design items states its behavioural rule as a sentence.
- **Completeness, unknowns, regression guard, matrix, explainer, level**: `E1`/`E2` verified the affected packages and `f0730` specs; `Overrides: none` matches `zn affected` and `tests/acceptance`; Producer/Consumer/Lifecycle Matrix covers all four lines; `zn explain d0854` passes (`ok`); `d0854` is small and self-contained and stays `risk: normal` (no `Level:` raise needed).

## Code checks
- **Correctness**: Verified `scanTrackerDocs` (`questions.go:181-186`) sets `stale = "empty-raft"` only when `stale == ""` (preserving `done`, `retired`, and `closed`) for `/rafts/` docs with empty `issues` (`""`, `"[]"`, `"[ ]"`), `scanDispatchFiles` (`questions.go:258-275`) marks `!hasMeta` as `staleReason = "missing"`, skips and increments `skippedStale` by default, and emits `[stale: missing]` under `--all`, and `ruledBulletRe` (`map.go:95`) adds case-insensitive `\bRULED\s+[0-9]{4}-[0-9]{2}-[0-9]{2}\b`. Ran `go test -count=1 ./internal/cmd/questions/... ./internal/questions/...` (pass), `go test -count=1 ../tests/acceptance/f0730/questions_test.go` (5/5 pass), live `go test -count=1 -v ../../.trackers/z-nile/issues/active/d0854/acceptance/questions_stale_test.go` (3/3 pass), `zn check d0854` (pass), and `zn promote-check R0594` (pass). Did not re-run `z-nile/check.sh --affected` per `gate-runs-leak-kernel-memory` (`data.kalloc.1024` at 6,143,892; `zn finish d0854` already passed full `go test` on commit `3a33b326df`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `A .trackers/z-nile/issues/active/d0854/acceptance/watch.txt`, which `zn finish` generates and `preserve_approval.go`/`done.go` exempt. Neither `check.sh` nor `acceptance/questions_stale_test.go` was modified.
- **Weak tests**: Unit tests (`questions_test.go`, `map_test.go`) and acceptance tests (`questions_stale_test.go`) cover positive and negative cases (live `R0022` kept, unruled bullets kept, `--project` exclusion, `--all` labels, uppercase and lowercase `RULED`), with no wall-clock or randomness dependency.
- **Design adherence**: Implementation matches `d0854.md` Design items 1–3 with no unrecorded deviations.
- **Architecture rules**: Pure regex parsing stays in `z-nile/go/internal/questions/map.go`; filesystem scanning stays at the CLI edge in `z-nile/go/internal/cmd/questions/questions.go` (`zz-arch`).
- **Performance**: O(1) string/regex checks per item; no extra directory walks or network calls.
- **Repository safety**: Tests run in `t.TempDir()` with `cleanEnv()`, `@example.invalid` git identity, and `pickman_signal_jail` in `check.sh`; no guards touched and no writes outside `.cache`/temp fixtures.
- **Everything in the first round**: Full diff and trace reviewed in Round 1.
- **Lessons**: Checked `zn lessons --for R0594 --diff --mode final --when build --full`; no lesson violated, `reworks: f0730` is set, and `lessons_harvest` is suspended by `origin/main:z-nile/settings.toml`.
- **Ruling line**: No `shipped:` or `Ruled (user, ...), shipped: no:` line added in the diff.
- **Bounded commands**: No unbounded background processes or scripts in the diff.
- **Regressions & Overrides**: `Overrides: none`; no promoted acceptance spec modified; `f0730` suite passes 5/5.
- **Mutants**: Suspended by `origin/main:z-nile/settings.toml` (`mutants = "suspended"`).
- **Comprehension goldfish & Evidence verification**: Verified capture, design, exchange (`001-question.md`/`002-answer.md`), `Verification log`, and `trace.md` (`zn trace R0594 --check --file ...` passed) against live test runs.
- **Code simplification**: Minimal 16-line production change across two files with no dead code or unnecessary indirection.
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; offline, fast Go tooling with no violations.

## Judged criteria (final mode)
- none (d0854 has no judged criteria).

Verdict: approve
