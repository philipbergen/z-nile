# Review 001: R0586 (final mode)
Inputs: `b152175bcf` (HEAD on `R0586/1/c0845`, code commit `2a94db2710`), `origin/main` at `36a32f1793`; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0586/R0586.md`, `check.sh`, `trace-001.md`; `.trackers/z-nile/issues/active/c0845/c0845.md`, `check.sh`, `decisions.md`, `explainer.html`, `acceptance/narrow_test.go`, `acceptance/watch.txt`; `z-nile/tests/acceptance/f0533/report_test.go`, `docs_test.go`; `taste.md`; `z-nile/README.md` (`## Avoid / Tried & rejected`).

No findings.

## Checks summary
- **Correctness**: `z-nile/tests/acceptance/f0533/report_test.go:78-90` (`TestF0533DreamRefusesAnotherWindow`) narrows the loop to `[]string{"7"}` and asserts exit `2`, `strings.Contains(errOut, "--since")`, and `report == ""`. `z-nile/tests/acceptance/f0533/docs_test.go:41-49` (`TestF0533DocsNameDream`) accepts either `` `zn dream [--since 1d\|7d] [--cli <name>]` `` or `` `zn dream [--since <N><d\|w\|m\|q\|y>] [--cli <name>]` `` while preserving all other `zz-rules/SKILL.md` and `z-nile/README.md` anchors. `zn check c0845` hit proof-cache (`aeeb00c7e4c3`), `zn promote-check R0586` passed, `gofmt -l` was empty, and direct Go test runs under `zn run --time 180` with `.cache` `TMPDIR` passed all four tests (`TestC0845AC1ReportNarrowsRefusal`, `TestC0845AC2DocsAcceptDreamSinceRanges`, `TestF0533DreamRefusesAnotherWindow`, `TestF0533DocsNameDream`). Note: `ZN_PROOF_CACHE=off zn check c0845` could not run inside this nested outer sandbox (`znlive pool-exec: refused error: context canceled` / `signal-jail` cannot nest `sandbox-exec`), matching the author's verification log.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.../check.sh' '.../acceptance/**'` lists only `A .trackers/z-nile/issues/active/c0845/acceptance/watch.txt`, which `zn finish` generates automatically (`deliveryutil.WatchCaptureFolder`) and which accurately lists the two modified `f0533` test files. No sequestered `check.sh` or `acceptance/` test file was modified.
- **Weak tests**: `acceptance/narrow_test.go` exercises the real `f0533/{report_test,docs_test}.go` files black-box against both current `main` and `f0819`-shaped inputs plus negative tamper cases (`exit0`, `no-since-msg`, `writes-report`, dropped `--since` usage, dropped `.cache/dream/`, dropped `f0533` tag). No wall-clock or randomness dependency.
- **Design adherence**: Diff (+8/-4 lines across 2 files) matches `c0845.md` Design steps 1-2 with zero deviations.
- **Architecture rules**: Go-only tests in `z-nile/tests/acceptance/f0533/`; no Luau added; `gofmt` clean.
- **Performance**: Reduces `TestF0533DreamRefusesAnotherWindow` subprocess invocations from 3 to 1.
- **Repository safety**: `narrow_test.go` writes only to `t.TempDir()` / `TMPDIR` (which `check.sh` places inside `.cache/c0845-gotest.*` and removes on exit); no writes outside `.cache`, no signal/kill calls, no guard weakening.
- **Lessons**: Checked `zn lessons --for R0586 --diff --mode final --when build --full`; no lesson defects repeated. `[gate] lessons_harvest = "suspended"` in `z-nile/settings.toml`. No `reworks:` needed (prerequisite chore for `f0819`, matching `c0735`/`f0725`).
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` line added by this branch diff (`idea-review-001 F1` owner ruling was already on `origin/main`).
- **Bounded commands**: `c0845/check.sh` runs `pickman_signal_jail -- go test -count=1 -timeout 300s`; `c0845.md` E1 ran via `zn run --time 180`; no unbounded commands in diff.
- **Regressions & Overrides**: `c0845.md` `Overrides:` explicitly lists both `tests/acceptance/f0533/report_test.go (c0845)` and `tests/acceptance/f0533/docs_test.go (c0845)`. No other promoted acceptance spec is modified or broken by this diff.
- **Mutants**: Skipped (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Comprehension goldfish & Evidence verification**: Verified end-to-end against `zn capture c0845`, `c0845.md`, `Verification log`, and `trace.md`; `zn trace R0586 --check` passes.
- **Code simplification**: Diff is minimal (+8/-4 lines).
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no violations.
- **Unreviewed design (`c0845`, `risk: normal`)**: Audited against Design mode checks — scope matches `zn capture c0845`, Behavioral rules and Producer/Consumer/Lifecycle Matrix are complete, E1 stub-fixture sanity check was run bounded, `explainer.html` passes `zn explain c0845` with zero purple, and `risk: normal` is appropriate (no `Level:` or `Approval:` raise).

## Judged criteria (final mode)
None.

Verdict: approve
