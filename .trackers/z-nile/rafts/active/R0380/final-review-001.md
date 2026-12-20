# Review 001: R0380 (final mode)
Inputs: commit `07061d22dfbec8d1ce8eea42e15e6afe2f4dc480` (layer commit `6b3927cd3c14ab4785be01bc15bb210aec8e3fc7`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0380/{R0380.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/f0598/{f0598.md,check.sh,guesses.md,harvest.md,approval.md,design-review-003.md,results.txt,acceptance/wait_test.go}`, `taste.md`, `z-nile/README.md`, `origin/main:z-nile/settings.toml`

### F1 [medium] t=0 post-fetch Check() runs before initial prevSnap, creating a 60s missed-approval window
Where: `z-nile/go/internal/cmd/approve/wait.go:171-179`
Evidence: At `t=0`, after `runRemote()` completes, `RunWaitLoop` calls `deps.Check()` at line 175 and only initializes `prevSnap := deps.Snapshot()` afterward at line 179:
```go
runRemote()
if ctx.Err() != nil {
    return waitCtxExit(ctx.Err())
}
if deps.Check() {
    return 0
}
nextRemoteAt := deps.Now().Add(remoteInterval)
prevSnap := deps.Snapshot()
```
In contrast, every other check site in `RunWaitLoop` (`wait.go:195-197`, `wait.go:229-231`, `wait.go:241-243`) captures `prevSnap = deps.Snapshot()` before calling `deps.Check()`. If a local approval (writing `approval.md`) or a sibling-worktree ref update lands while the `t=0` post-fetch `deps.Check()` is running (which performs `store.OpenTracker`, `query.CheckApproval`, and git-backed `deliveryutil.ReworkStateFor` across all listed IDs), `deps.Check()` returns `false`, and line 179 then hashes the already-updated approved state into `prevSnap`. Every subsequent 200ms local watch tick compares `snap != prevSnap` as `false` and skips `deps.Check()` for the full 60-second `remoteInterval`, missing the 1-second local-detection contract of `f0598:S1` / `f0598:AC3`.
Critique: This is a real TOCTOU window during startup that silently degrades local wakeup from `<= 1s` to `60s`, and `wait_test.go` has no test covering a mutation during `t=0`'s post-fetch `Check()`. Moving `prevSnap := deps.Snapshot()` ahead of `runRemote()` would be the wrong fix: `runRemote()` itself can advance `refs/remotes/origin/main` or sync `main`, which would make `prevSnap` stale immediately and trigger a redundant between-tick `runSync()` + `Check()` on the very first 200ms tick.
Consequences: Initializing `nextRemoteAt := deps.Now().Add(remoteInterval)` and `prevSnap := deps.Snapshot()` strictly after `runRemote()` (and its `ctx.Err()` check) and strictly before `if deps.Check()` absorbs `runRemote()`'s own changes while ensuring any concurrent local change during `deps.Check()` differs from `prevSnap` and triggers a re-check on the next 200ms tick. `deps.Snapshot()` is then called once on the path where `t=0` remote fetch resolves an approval; immediate offline local passes (`wait.go:163`) and already-expired deadlines (`wait.go:113`) still return before calling `Snapshot()`, and no test asserts zero `Snapshot()` calls after `runRemote()`.
Recommendation: Reorder `z-nile/go/internal/cmd/approve/wait.go:175-179` so `nextRemoteAt := deps.Now().Add(remoteInterval)` and `prevSnap := deps.Snapshot()` run before `if deps.Check() { return 0 }`. Add a deterministic fake-clock unit test in `z-nile/go/internal/cmd/approve/wait_test.go` where the `t=0` post-fetch `Check()` returns `false` while mutating the snapshot/approval state mid-call, asserting `RunWaitLoop` re-checks on the next `localInterval` tick (`200ms`) and exits `0` with only the single `t=0` `Fetch` call.
Erred: zz-execute
Upstream: none

### F2 [low] Duplicated remote-fallback block inside RunWaitLoop
Where: `z-nile/go/internal/cmd/approve/wait.go:189-200` and `z-nile/go/internal/cmd/approve/wait.go:223-234`
Evidence: The 12-line block checking `if !now.Before(nextRemoteAt)` (`runRemote()`, `ctx.Err()` check, `nextRemoteAt = deps.Now().Add(remoteInterval)`, `prevSnap = deps.Snapshot()`, `if deps.Check() { return 0 }`, `continue`) appears verbatim twice inside `RunWaitLoop`'s `for` loop.
Critique: Duplicating the remote-cycle body makes future changes to snapshot ordering, remote timeout accounting, or check sequencing easy to apply to only one branch.
Consequences: Replacing lines 223-234 with `if !now.Before(nextRemoteAt) { continue }` delegates post-sleep remote ticks to the single top-of-loop branch (`wait.go:189-200`), adding only a side-effect-free `deps.Now()` read with identical fake-clock and wall-clock timing.
Recommendation: Replace `z-nile/go/internal/cmd/approve/wait.go:223-234` with `if !now.Before(nextRemoteAt) { continue }`.
Erred: none
Upstream: none

## Code checks summary
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0380/trace.md` and verified `./zn trace R0380 --check` (`ok: R0380`). Every claim maps to real design lines, green `check.sh` criteria, and changed source lines; every changed source file is accounted for.
- **Correctness**: Ran `ZN_PROOF_CACHE=off ./zn check f0598` (6/6 criteria passed: AC1–AC6 including `gofmt`, `go vet`, `sigguard`, `approve -race`, `cmd/zn`, `boundcmd`, `modtest`, `porttest/approve/`, `c0692`, `c0476/agents-md`, `c0560/*`, `c0585/*`) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`). Found F1 (`t=0` `Check()` before `prevSnap`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` reports only `A .trackers/z-nile/issues/active/f0598/acceptance/watch.txt` (generated by `./zn finish`). No sequestered `check.sh` or acceptance spec was modified.
- **Weak tests**: `wait_test.go`, `boundcmd_test.go`, and `acceptance/wait_test.go` cover bounds, negative cases, fake-clock 60s interval, partial/invalidated approvals, same-mtime equal-length `approval.md` rewrites, sibling-worktree ref updates, non-`main` worktrees, `SIGTERM` exit 143, and `guard-bash` refusals; missing unit case for F1 noted above.
- **Design adherence**: Implementation matches `f0598.md` across `wait.go`, `approve.go`, `batch.go`, `walk.go`, `wave_b3.go`, `main.go`, `boundcmd.go`, `golden-approve__walk.txt`, `live-cli.watch.txt`, `AGENTS.md`, and `z-nile/skills/zz-rules/SKILL.md`.
- **Architecture rules (`zz-arch`)**: Pure stdlib Go (no CGO), exported symbols documented in one line, `RunWaitLoop`/`ParseWaitBounds` cleanly separated from `c.wait`, signal goroutine owned via `done` + `sigWG`, every wait bounded by context/deadline, `boundcmd.terminalForm` fails closed without adding `--until`/`--time` to `valuedOpts`, `modtest` green.
- **Performance**: Zero subprocesses and zero network calls on idle 200ms ticks; remote fetch every 60s; `sync` only on `main` when `HEAD != origin/main`.
- **Repository safety**: `sigguard` clean, no guard files weakened, fixtures isolated under `t.TempDir()` with `owner@example.invalid` and stripped `GIT_*`/`ZN_*` env vars, `check.sh` runs under `pickman_signal_jail` and `tests/run`.
- **Everything in the first round**: Full diff and all tests audited.
- **Lessons**: Checked `./zn lessons` and `f0598/harvest.md`; `[gate] lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`.
- **A ruling line in the diff**: None added.
- **Bounded commands**: No unbounded loops, detachers, or bare `lune run` added; `wave_b3.go` passes `--sync-board` to `sync.Run` so no detached `zn-sync-board` process escapes.
- **Regressions and Overrides**: Diff edits zero promoted acceptance specs; all five overridden specs (`c0560/*`, `c0585/*`, narrowed by `c0599` + `c0721`), `c0476/agents-md`, and `c0692` pass.
- **Mutants**: Exempt (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Comprehension goldfish**: Confirmed `wave_b3.go` restack preserved both `"approve"` and `"merge-ready"`, and all design-review-001/002 commitments are implemented.
- **Evidence verification**: Independently observed `ZN_PROOF_CACHE=off ./zn check f0598` (6/6 PASS), `z-nile/check.sh --affected` (`GATE PASSED`), and `./zn trace R0380 --check` (`ok: R0380`).
- **Code simplification**: Flagged duplicated remote-cycle block as F2.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no violations.
- **Taste**: Checked `taste.md`; pure Go stdlib, offline-fast zero-fetch startup when already approved, bounded CLI.
- **Design review / Level**: `f0598` is `risk: risky` with passing `design-review-003.md` (`Verdict: approve`); no `Level:` raise needed.

## Judged criteria (final mode)
- none (`f0598` defines no Judged criteria)

Verdict: changes
