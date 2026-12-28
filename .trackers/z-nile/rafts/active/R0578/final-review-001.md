# Review 001: R0578 (final mode)
Inputs: 3fc0b8aa7c955e0e9556f3e3e37b8fc52e7af6a8 (code commit 175df931945f1378862d89ea83e6cdcfb8dbd752), .trackers/z-nile/rafts/active/R0578/R0578.md, .trackers/z-nile/issues/active/c0833/c0833.md, .trackers/z-nile/issues/active/c0833/check.sh, git diff origin/main...HEAD

### F1 [high] `TestAppKeepsItsPortAcrossRestart` still runs `r.stopAutostarted` four times under the 2s default budget
Where: `z-nile/go/cmd/znlive/app_test.go:317,324,330,335` and `z-nile/go/cmd/znlive/autostart_test.go:18-25`
Evidence: `TestAppKeepsItsPortAcrossRestart` calls `r.stopAutostarted(r.dir)` four times (including three times mid-test before checking restart/port behavior). `stopAutostarted` in `z-nile/go/cmd/znlive/autostart_test.go:20,25` calls bare `r.zn(dir, "status")` and `r.zn(dir, "shutdown")`, which run with `ZN_LIVE_CALL_BUDGET=` cleared by `r.env()` (`z-nile/go/cmd/znlive/znlive_test.go:84`) and therefore still use the 2s default. Under high CPU load, if `r.zn(dir, "status")` times out at 2s (exit 3), `stopAutostarted` hits `if code != 0 { return }` and silently returns without stopping the running daemon — causing the subsequent `os.Stat(filepath.Join(r.dir, "http"))` assertion at `app_test.go:332` to false-fail or `net.Listen` at `app_test.go:337` to skip; if `r.zn(dir, "shutdown")` times out at 2s, the daemon stays alive until the 3s loop SIGKILLs it and fails the test with `daemon <pid> did not shut down`.
Critique: Even within one of the two tests `c0833` explicitly set out to harden, the 2s flake path remains open because `c0833`'s unreviewed Design patched calls only inside `app_test.go` and `review3_test.go` rather than hardening `r.env()` (or `stopAutostarted`). A tempting quick fix is adding `ZN_LIVE_CALL_BUDGET=20` only inside `stopAutostarted`, which would still leave the other 70+ `r.zn(...)` calls across `cmd/znlive` vulnerable (see F2).
Consequences: Setting `ZN_LIVE_CALL_BUDGET=20` in `r.env()` (`znlive_test.go:84`) and explicitly clearing `ZN_LIVE_CALL_BUDGET=` only in `TestOneShotBudgetEndsAStoppedDaemonCall` (`budget_test.go:27`) via `r.znEnv(r.dir, []string{"ZN_LIVE_CALL_BUDGET="}, "claims")` hardens `stopAutostarted` and every non-budget `cmd/znlive` test at once, but requires updating `Touched modules` and sequestered `c0833/check.sh` AC2 (which currently pins `r.zn(r.dir, "claims")` in `budget_test.go`). Every test in `budget_test.go` and `autostart_test.go` must be audited during redesign to confirm no other test relies on the unset 2s default (`TestBudgetIsSettableAndWaitIsExempt` already passes `ZN_LIVE_CALL_BUDGET=1` explicitly).
Recommendation: Return `c0833` to design (`Level: risky`) and redesign `r.env()` in `z-nile/go/cmd/znlive/znlive_test.go` to set `ZN_LIVE_CALL_BUDGET=20` by default while `TestOneShotBudgetEndsAStoppedDaemonCall` (`budget_test.go:27`) explicitly clears `ZN_LIVE_CALL_BUDGET=` via `r.znEnv`, updating `Touched modules` and `check.sh` accordingly (the executor cannot edit sequestered `check.sh` or expand outside `Touched modules`).
Erred: z-design
Upstream: none

### F2 [high] Unapproved scope narrowing drops "and related `livecmd`/`znlive` tests" from the captured problem
Where: `.trackers/z-nile/issues/active/c0833/c0833.md:21,27,34-45,77-78` vs `zn capture c0833` (`fecc4a7bd6` / `4b888339b5`)
Evidence: The captured Problem (`fecc4a7bd6`: `Harden TestWriteRightAfterShutdown and 2s znlive/livecmd test timeouts against full-suite CPU load`; `4b888339b5`: `...TestWriteRightAfterShutdown (...), TestAppKeepsItsPortAcrossRestart (...), and related livecmd/znlive tests fail with no answer in 2s (exit status 3) under high CPU load...`) and Solution (`Harden the timeout and readiness handling in TestWriteRightAfterShutdown, TestAppKeepsItsPortAcrossRestart, and related livecmd/znlive tests...`) require hardening related `livecmd`/`znlive` 2s test timeouts as well. However, `c0833`'s Design and AC1 only touch two functions (`TestWriteRightAfterShutdown` and `TestAppKeepsItsPortAcrossRestart`), with no `Scope decision (user, YYYY-MM-DD)` or `Decided with the user` line. Over 70 other `r.zn(...)` calls across `z-nile/go/cmd/znlive/` (`app_test.go`: 15, `autostart_test.go`: 9, `bench_test.go`: 6, `review_test.go`: 20, `review3_test.go`: 4 including `TestDaemonExitsWhenUnreachable` at lines 138/145/155, `znlive_test.go`: 17 including `r.serve` at line 97) still run on the 2s default, and `z-nile/go/internal/livecmd/notify_test.go:74,97` still uses hardcoded `2 * time.Second` timeouts (`case <-time.After(2 * time.Second):`).
Critique: Because `c0833` skipped design review, it dropped part of the captured scope without owner approval and locked that narrowing into AC2 (`check.sh:12`), dismissing `r.env()` in Steelman on the false premise that `budget_test.go` could not be updated to clear `ZN_LIVE_CALL_BUDGET=` explicitly.
Consequences: Returning `c0833` to design (`Level: risky`) lets the designer either deliver the full captured scope (hardening `r.env()` for `cmd/znlive` and auditing/widening `internal/livecmd` 2s test timeouts such as `notify_test.go:74,97`, while keeping production `callBudget()` at 2s and `TestOneShotBudgetEndsAStoppedDaemonCall` explicitly testing the 2s default) or escalate to the user for an explicit `Scope decision (user, YYYY-MM-DD)` if only those two tests should be changed.
Recommendation: Return `c0833` to design (`Level: risky`): either widen Design, Touched modules, and `check.sh` to cover all non-default-budget `cmd/znlive` `r.zn` tests (via `r.env()`) and `internal/livecmd` 2s test timeouts (`notify_test.go:74,97`), or escalate to the user for a `Scope decision (user, YYYY-MM-DD)` narrowing the ticket to only the two tests.
Lesson: z-design/full-enforcement-means-every-clause
Erred: z-design
Upstream: none

### F3 [high] Sequestered `check.sh` AC1 is vacuous and passes on a partial or comment-only edit
Where: `.trackers/z-nile/issues/active/c0833/check.sh:10-11`
Evidence: AC1 in `check.sh` runs `grep -q "ZN_LIVE_CALL_BUDGET=20" go/cmd/znlive/review3_test.go && grep -q "ZN_LIVE_CALL_BUDGET=20" go/cmd/znlive/app_test.go`. A partial edit that updates only 1 of 4 calls in `TestAppKeepsItsPortAcrossRestart` (leaving the other 3 on the 2s default) and 1 of 2 calls in `TestWriteRightAfterShutdown` — or even a comment `// ZN_LIVE_CALL_BUDGET=20` anywhere in each file — passes `check.sh` with exit 0. Moreover, `check.sh` executes no Go tests and `c0833` has no Go acceptance test under `acceptance/`.
Critique: A file-wide `grep -q` does not prove that every target call uses the hardened budget or that the tests pass. Because `check.sh` is sequestered during execution, the executor cannot strengthen it without returning `c0833` to design.
Consequences: In redesign, replacing the `grep -q` checks with a Go acceptance test under `acceptance/` (run via `pickman_signal_jail -- go test`, with the promoted fallback `[[ -d $A ]] || A="$PWD/tests/acceptance/c0833"`) that inspects the Go AST (checking `r.env()` sets `ZN_LIVE_CALL_BUDGET=20` and `TestOneShotBudgetEndsAStoppedDaemonCall` explicitly clears it, or checking zero bare `r.zn(` calls remain in target functions) and runs the affected tests guarantees a partial or comment-only edit fails.
Recommendation: During redesign (`Level: risky`), replace the vacuous `grep -q` in `c0833/check.sh` with a Go acceptance test under `acceptance/` (run under `pickman_signal_jail -- go test`) that verifies the full budget configuration via AST/behavioral checks and runs the hardened tests, and record a stub-fixture sanity check in `Unknowns & experiments`.
Lesson: zz-test/no-vacuous-pass
Erred: z-design
Upstream: none

### F4 [medium] Unreviewed `normal` design omits `explainer.html` and the Producer / Consumer / Lifecycle Matrix
Where: `.trackers/z-nile/issues/active/c0833/` and `.trackers/z-nile/issues/active/c0833/c0833.md`
Evidence: `zn explain c0833` fails with `- .trackers/z-nile/issues/active/c0833/explainer.html: has no explainer page; copy z-nile/templates/explainer.html there and explain contract 8dd6bfc6328f8c5705b5b9bed5e88f47a8ef13b0154d4e5e16bf68566e69b4b5`. Additionally, `c0833.md` omits the four mandatory Producer / Consumer / Lifecycle Matrix lines (`Writers / producers`, `Readers / consumers`, `Runtime path-existence assumptions`, `Concurrent worktree / ticket blast radius`).
Critique: `z-design` step 5 requires `explainer.html` passing `zn explain <id>` before `design: ready`, and `zz-review` Design mode item 16 requires the four matrix lines. Skipping design review allowed both omissions through.
Consequences: None beyond creating `explainer.html` and adding the matrix lines during redesign.
Recommendation: During redesign (`Level: risky`), add `.trackers/z-nile/issues/c0833/explainer.html` passing `zn explain c0833` and add the four Producer / Consumer / Lifecycle Matrix lines to `c0833.md`.
Erred: z-design
Upstream: none

## Code checks summary
- **Correctness**: Fail (F1: `r.stopAutostarted` inside `TestAppKeepsItsPortAcrossRestart` still uses bare `r.zn` with 2s default). Ran `zn check c0833` (pass), `z-nile/check.sh --project z-nile --affected` (GATE PASSED), `zn promote-check R0578` (OK), and uncached `go test -count=1 -v -run 'TestWriteRightAfterShutdown|TestAppKeepsItsPortAcrossRestart|TestOneShotBudgetEndsAStoppedDaemonCall' ./cmd/znlive/` (PASS, 2.843s).
- **Sequestration**: Pass (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...` is empty; no sequestered `check.sh` or `acceptance/` files were modified).
- **Weak tests**: Fail (F3: sequestered `check.sh` AC1 is a vacuous `grep -q`).
- **Design adherence**: Code matches `c0833`'s written Design, but the unreviewed Design itself violates Scope fidelity (F2) and misses `stopAutostarted` (F1).
- **Architecture rules**: Pass (test-only edits in `z-nile/go/cmd/znlive/`; production `livecmd` untouched).
- **Performance**: Pass (test-only timeout budget change; no per-frame or O(n²) impact).
- **Repository safety**: Pass (no guards touched; no signal/kill calls touched; all tests run in `t.TempDir()`).
- **Everything in the first round**: Applied full Design mode (unreviewed `normal` design) and Code mode checklists.
- **Lessons**: Checked via `zn lessons`; F2 repeats `z-design/full-enforcement-means-every-clause` and F3 repeats `zz-test/no-vacuous-pass`. `lessons_harvest = "suspended"` in `z-nile/settings.toml`.
- **Ruling line**: Pass (none added in diff).
- **Bounded commands**: Pass (no unbounded processes or bare `lune run` added).
- **Overrides**: Pass (`Overrides: none`; no promoted `tests/acceptance/` specs changed).
- **Mutants**: Exempt (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Comprehension goldfish**: Checked full capture and diff end to end (caught F1 and F2).
- **Evidence verification**: Pass (commands and `trace.md` verified; `zn trace R0578 --check` returned `ok: R0578`).
- **Code simplification**: Pass for the current 6-line diff; the redesigned `r.env()` approach in F1/F2 is simpler and broader.
- **Avoid list**: Pass (checked `z-nile/README.md` `## Avoid / Tried & rejected`; none violated).
- **Taste**: Pass (checked `taste.md`; none violated).

## Judged criteria (final mode)
- None (no Judged criteria in `c0833`).

Level: risky
Verdict: changes
