# Review 001: R0443 (final mode)
Inputs: commit 499ad6a17d7709bbe069436f194150a2e60f5c4a (tip 0a0f39f6af14ccc65f0188c948f30594ee05f605), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0443/R0443.md`, `.trackers/z-nile/issues/active/d0753/d0753.md`, `.trackers/z-nile/issues/active/d0753/check.sh`, `.trackers/z-nile/issues/active/d0753/acceptance/no_jailed_autostart_test.go`, `.trackers/z-nile/issues/active/d0753/explainer.html`, `z-nile/go/internal/livecmd/client.go`, `z-nile/go/internal/livecmd/client_autostart_test.go`, `z-nile/go/cmd/znlive/review3_test.go`, `taste.md`, `z-nile/README.md`

## Code checks summary
- **Correctness**: Verified all branches in `z-nile/go/internal/livecmd/client.go` (warm read-only `EvalSymlinks` + `wire.Dial`, `wire.ErrForeign`, `!mayStart` including `ZN_LIVE_NO_START=1` via `opts.envList()`, `checkUsage` and `appPage` before `autostartGuard`/`where.Prepare`, cold `!named` `autostartGuard()` refusal without creating `<main>/.cache/live`, `named` skipping guard, and `r.Dir = real` after `where.Prepare`). Verified `z-nile/check.sh --affected` (`GATE PASSED (affected)` in 56.5s) and uncached `ZN_PROOF_CACHE=off bash .trackers/z-nile/issues/active/d0753/check.sh` (`4/4 criteria passed`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` shows only `A .trackers/z-nile/issues/active/d0753/acceptance/watch.txt` (written by `./zn finish`); `check.sh` and `acceptance/no_jailed_autostart_test.go` are untouched.
- **Weak tests**: Both unit tests (`client_autostart_test.go`) and black-box Go acceptance tests (`no_jailed_autostart_test.go`) cover positive and negative cases (missing and existing empty default dir, warm default dir, named dir, nil guard, `ZN_LIVE_NO_START=1`, invalid usage, read op `index-list`) without wall-clock assumptions or internal-only assertions.
- **Design adherence**: Implementation matches `d0753.md` Change specification and Behavioral rules; the local test update to `z-nile/go/cmd/znlive/review3_test.go` (`TestDefaultDirectoryIsDecidedByItsRealPath`) is recorded as a deviation in `d0753.md`'s Verification log and preserves both the sandboxed refusal assertion and the unsandboxed stable-socket assertion.
- **Architecture rules**: Standard-library Go only, `gofmt -l` empty, `go vet` clean, `cmd/sigguard` clean, `internal/modtest` clean, zero new package edges (`testpool` already imported in `livecmd`), fail-closed guard with clear refusal wording.
- **Performance**: Zero extra syscalls, probes, or filesystem writes on warm calls, named-dir calls, and read ops.
- **Repository safety**: All tests isolate state and sockets in temp directories (`t.TempDir()`, `os.MkdirTemp`), shut down fixture daemons in `t.Cleanup`, and never touch the real repository or weaken any guard.
- **Everything in the first round**: Full diff and unreviewed `normal` design audited in round 1.
- **Lessons**: `./zn lessons livecmd autostart sandbox` returned `(none)`; no repeated lesson defects.
- **Ruling line**: None added in the diff.
- **Bounded commands**: No unbounded commands in the diff or tests; prep experiment E5 ran through `./zn run --time 45`.
- **Regressions and Overrides**: `Overrides: none`; no promoted acceptance specs modified; `z-nile/check.sh --affected` passed.
- **Mutants**: Skipped because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish & Evidence verification**: End-to-end ask from `./zn capture d0753` is satisfied; all claimed passes were directly re-run and observed.
- **Code simplification**: Diff is minimal and clear; no dead code or unnecessary abstraction.
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no conflicts.
- **Unreviewed design (`d0753`, `risk: normal`)**: Audited against Design mode checks (behavioral rules, unknowns/experiments including E5 stub-fixture check, Producer/Consumer/Lifecycle Matrix, scope fidelity against capture, `./zn explain d0753` ok, no over-pinning). No level raise needed.

## Judged criteria (final mode)
- none

Verdict: approve
