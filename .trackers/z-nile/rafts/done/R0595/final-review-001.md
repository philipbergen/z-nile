# Review 001: R0595 (final mode)
Inputs: edd267deef13928801b1737ecfb93b3d6537ff2b (layer commit 7098f79833b79cac255a38d0abf142041c588b17), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0595/R0595.md`, `.trackers/z-nile/issues/active/d0855/{d0855.md,guesses.md,decisions.md,explainer.html,check.sh,acceptance/reopen_epoch_test.go}`, `/Users/philipbergen/code/pickman/.cache/dispatch/R0595/trace.md`

## Findings
none

## Code checks
- **Correctness**: Verified `trackerfmt.MaxDesignN`, `trackerfmt.ReadyToDraftCommit`, `query.DesignMinRound`, `query.RunRounds` / `FormatRoundLine`, and `dispatch/step.go` (`roundStep`). Re-ran `gofmt -l` (empty), `go vet ./internal/trackerfmt ./internal/cmd/query ./internal/cmd/dispatch` (exit 0), targeted `go test -count=1` on `trackerfmt` (0.042s), `query` (46.333s), and `dispatch` (29.171s), and `ZN_PROOF_CACHE=off zn check d0855` (4/4 ACs PASS).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` shows `M .trackers/z-nile/issues/active/d0855/acceptance/reopen_epoch_test.go` (covered by build guesses `G1` and `G2`, audited below) and `A .trackers/z-nile/issues/active/d0855/acceptance/watch.txt` (exempt watch map listing the 7 touched Go files). `check.sh` is untouched and `Overrides: none` is unchanged.
- **Weak tests**: Unit tests (`trackerfmt/rounds_test.go`, `query/rounds_test.go`, `dispatch/reopen_test.go`) are parallel and cover edge cases, fail-closed malformed `rework.md`, currently-ready fast path, second reopen, and relative epoch round prompt framing. Black-box acceptance tests (`acceptance/reopen_epoch_test.go`) run the compiled `zn` binary end-to-end against temp git repos with negative cases (AC2 refusal without CLI invocation; AC4 `c0161` `Design record:` refusal).
- **Design adherence**: Implementation matches `d0855.md` Rules R1–R7 and all 7 Touched modules; build guesses `G1`/`G2` are recorded in `guesses.md` and `decisions.md`.
- **Architecture rules**: Pure logic in `z-nile/go/internal/trackerfmt`, single shared edge reader `query.DesignMinRound` using `cli.GitRun`, acyclic imports, standard library only, fail-closed on parse/git errors, all exported symbols documented.
- **Performance**: Fast path returns `1` immediately when no `design-review-*` exists on `origin/main` or `design: ready`; first-parent doc walk stops early at the first `ready -> draft` pair.
- **Repository safety**: All test fixtures use `t.TempDir()` and commit as `@example.invalid`, fake `claude` lives under `.cache/bin/claude`, no guard files weakened, no signal/kill calls introduced.
- **Lessons & harvest**: `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`; `reworks: c0161` and `fixes: [c0161]` are set accurately; no required checks skipped.
- **Ruling line in the diff**: None added.
- **Bounded commands**: Acceptance test subprocesses use `context.WithTimeout` (90s) and `check.sh` runs under `pickman_signal_jail` with `-timeout 180s`; no unbounded commands or detachers.
- **Regressions and Overrides**: `Overrides: none`; no promoted acceptance specs under `tests/acceptance/` modified.
- **Mutants**: `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish & Evidence verification**: Re-checked `zn capture d0855`, `d0855.md`, `trace.md` (`zn trace R0595 --check` -> `ok: R0595`), and re-ran all unit and acceptance checks directly.
- **Code simplification**: Clean, minimal, no dead code or unnecessary indirection.
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no violations.
- **Unreviewed design check (`d0855`, `risk: normal`)**: Scope matches `zn capture d0855`; `Producer / Consumer / Lifecycle Matrix` covers all four required items concretely; `Unknowns & experiments` E1–E3 are verified; `zn explain d0855` passes (`contract 768797dee69510a42ab456a3e6c53d2ef83fd5c03a36ff188e2424a948eeb28b`). Risk level `normal` is appropriate (no `Level:` raise needed).

Acceptance audit: d0855 pass — acceptance/reopen_epoch_test.go: minimal fixture/env adaptations (PATH prepend `.cache/bin`, copy `z-nile/lib/fence.sh`, strip `ANTIGRAVITY_*`, write fake `review.md` to `ZN_DISPATCH_DIR`, and set `design-review-006.md` to `Verdict: approve` without `Design record:` before AC4's `c0161` `prepared` check) covered by build guesses G1/G2; all four acceptance invariants and `Overrides: none` remain intact.

## Judged criteria (final mode)
none

Verdict: approve
