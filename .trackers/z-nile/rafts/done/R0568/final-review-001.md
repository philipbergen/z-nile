# Review 001: R0568 (final mode)
Inputs: commit 2a9fb80221c00002c91d877dc1cfb587c3685b39; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0568/R0568.md`; `.trackers/z-nile/issues/active/c0821/c0821.md`, `check.sh`, `decisions.md`, `acceptance/band_order_narrow_test.go`, `explainer.html`; `z-nile/tests/acceptance/f0755/grand_plan_test.go`; `.trackers/z-nile/issues/done/f0755/check.sh`; `taste.md`

No findings.

## Checklist summary
- **Correctness**: `TestAC1_ExclusiveCrossTributaryPlacementAndOrdering` in `z-nile/tests/acceptance/f0755/grand_plan_test.go` branches cleanly on `Boolean(h.doc.querySelector('[data-gp-section="ready"]'))`, preserving the exact 5-band contract (`R.god.PLACEMENTS`, per-band tributary lists, `recent < done-divider < done`) when absent, and enforcing strictly increasing ranks in `["running", "blocked", "blocking", "ready", "recent", "done"]`, all 8 expected tributaries, Done-divider separation, `done-newer -> done-older` within `recent`/`done`, and `recent-newer -> recent-older` when present. Verified `./zn check c0821` (proof-cache hit `14916f74dd07`), direct Go runs of `band_order_narrow_test.go` (`TestAC1` PASS, `TestAC2` 8/8 PASS, `TestAC3` PASS, 0.953s) and `f0755/grand_plan_test.go` (4/4 PASS, 0.105s), `./zn promote-check R0568` (`promote-check OK`), `gofmt -l` (clean), and `z-nile/check.sh --affected` (all checks pass except `go test (z-nile/go)` blocked by this outer sandbox's nested `sandbox-exec` signal-jail restriction; `z-nile/go` is untouched by R0568).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/c0821/acceptance/watch.txt`, which `./zn finish` synthesizes (`WatchCaptureFolder`) and z-nile exempts from sequestration/acceptance-audit. `check.sh` and `acceptance/band_order_narrow_test.go` are untouched.
- **Weak tests**: Fixed timestamp (`NOW_MS = Date.parse("2026-12-26T12:00:00Z")`), no randomness or wall-clock dependence; real `z-nile/app` and 6-band stubs plus 8 negative subtests in `TestAC2`.
- **Design adherence**: Matches `c0821.md` Design verbatim, honors owner Scope decisions (Q1 Option A, Q2 Option B), and leaves `TestAC2`–`TestAC4`, `z-nile/app/`, `z-nile/go/`, and `done/f0755/check.sh` untouched.
- **Design check (no prior design-review-NNN.md)**: `c0821` is a `normal` test-only chore; scope fidelity matches capture + owner Scope decisions, `explainer.html` passes `./zn explain c0821`, Producer/Consumer/Lifecycle Matrix is complete (including disjointness from active `c0822`), stub-fixture sanity check (E2) is recorded, and `risk: normal` is appropriate (no `Level:` raise).
- **Architecture rules & Code simplification**: Single minimal `if (!hasReadyBand) ... else ...` branch inside `TestAC1`; zero production code or helper bloat.
- **Performance**: `grand_plan_test.go` runs in 0.105s; `c0821` acceptance suite runs in 0.953s.
- **Repository safety & Bounded commands**: All test temp dirs use `t.TempDir()` or `$PWD/.cache/c0821-*` cleaned on exit; all subprocesses use `context.WithTimeout` + `exec.CommandContext`; `check.sh` runs under `pickman_signal_jail` with explicit `-timeout`. No real-repo writes or guard changes.
- **Overrides & Regressions**: `Overrides: z-nile/tests/acceptance/f0755/grand_plan_test.go (c0821)` matches the sole promoted spec changed; `done/f0755/check.sh` has no digest pin and stays green.
- **Lessons, Mutants, Ruling lines, Avoid list, Taste**: `lessons_harvest` and `mutants` are suspended in `origin/main:z-nile/settings.toml`; no ruling lines added; no Avoid entries or `taste.md` rules violated.
- **Trace**: `trace.md` verified with `./zn trace R0568 --check --file ...`; all claims and changed source files accounted for.

## Judged criteria (final mode)
- None defined for `c0821`.

Verdict: approve
