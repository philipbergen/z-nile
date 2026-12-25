## 2026-12-24, c0570, step

### Decided and why
- Implemented the full `c0570` design across `trackerfmt`, `checkdesign`, `query`, `finish`, `done`, `approve`, `work`, `dispatch/prompt.go`, `z-nile/tests/tooling/live-cli.watch.txt`, and the four skill files (`zz-execute`, `zz-review`, `zz-test`, `z-approve`).
- Kept `checkdesign.Overrides` field names intact by delegating `checkdesign.OverridesOf` to `trackerfmt.OverridesOf` (preserving `None` and `Template` alongside the new canonical `Value`/`SubLines`/`IsNone`).
- Kept `trackerfmt.ParseAcceptanceAudits` regex matching on `payload` directly with `(?i)` so byte slice indices match even with multi-byte UTF-8 characters.
- Updated `approve/wait.go` alongside `approve/approve.go` and `approve/batch.go` because it is the third caller of `checkOne`.
- Used `completion.NextRound` in `approve/land.go` instead of `len(onMain)+1` so round gaps cannot miscompute `minRound`.
- Kept `trackerstate.go`, `z-nile/templates/prompt.md`, `z-nile/lib/fence.sh`, and sequestered `check.sh`/`acceptance/` files completely untouched.
- Stopped instead of bypassing `signal-jail` or editing sequestered `check.sh` when `ZN_TEST_POOL=off` caused AC1–AC3 in `./zn check c0570` to fail inside this outer macOS sandbox while AC4 passed through the `znlive` pool.

### Done and left
- Done and committed on `R0452/1/c0570`: full implementation, unit tests (`trackerfmt`, `query`, `finish`, `done`, `approve`, `work`), `live-cli.watch.txt` entries for the 3 new Go files, doc/prompt updates.
- Verified passing:
  - `gofmt -l z-nile/go .trackers/z-nile/issues/active/c0570/acceptance` (empty), `go vet ./...`, `go run ./cmd/sigguard .`
  - `./zn reach-check`, `./zn watch-check`, `./zn promote-check c0570` (`promote-check OK`)
  - `go test -count=1` on `trackerfmt`, `checkdesign`, `query`, `finish`, `done`, `approve` (including `-race` on `TestCheckBatchDeterministicExtraLinesAndLandChecks`), `work`, `dispatch`, `modtest`, `trackerstate`, `trackerindex`, `completion`, `check`, `stagegate`, `mergeready`, `trace`, `guess`, `ready`, `deliveryutil`, `stateutil`, `cmd/zn`
  - `./zn check c0570` AC4 (`PASS` via `znlive` test worker pool)
  - Direct scratch copy of `c0570/acceptance/*.go` with `go test -count=1 -v .` under `./zn run --time 180`: AC1 (13/13), AC2 (3/3), AC3 (1/1) all PASS (`ok c0570acc 15.347s`)
- Left:
  - Run `./zn check c0570` outside the outer Antigravity sandbox (or on a runner where `sandbox-exec` can nest or without `ZN_TEST_POOL=off`), append Verification log, run `./zn finish c0570`, `./zn trace R0452`, `z-nile/check.sh --affected` (98 packages, allow >180s), final review, and `./zn done R0452`.

### Key files
- `z-nile/go/internal/trackerfmt/overrides.go`, `z-nile/go/internal/trackerfmt/acceptance_audit.go`, `z-nile/go/internal/trackerfmt/acceptance_audit_test.go`
- `z-nile/go/internal/cmd/query/acceptance.go`, `z-nile/go/internal/cmd/query/acceptance_test.go`, `z-nile/go/internal/cmd/query/guesses.go`
- `z-nile/go/internal/cmd/checkdesign/checkdesign.go`, `z-nile/go/internal/cmd/finish/finish.go`, `z-nile/go/internal/cmd/finish/guards_test.go`
- `z-nile/go/internal/cmd/done/done.go`, `z-nile/go/internal/cmd/done/acceptance_audit_test.go`
- `z-nile/go/internal/cmd/approve/{apply,approve,batch,gather,land,place,plumbing,run,wait}.go`, `z-nile/go/internal/cmd/approve/acceptance_audit_test.go`
- `z-nile/go/internal/cmd/work/{work,workread}.go`, `z-nile/go/internal/cmd/work/acceptance_audit_test.go`
- `z-nile/go/internal/dispatch/prompt.go`, `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/skills/{z-approve,zz-execute,zz-review,zz-test}/SKILL.md`
- `.trackers/z-nile/issues/active/c0570/check.sh` (sequestered; line 36 sets `ZN_TEST_POOL=off`)

### Tried and failed
- `./zn check c0570` inside this outer macOS sandbox: AC4 passed via the `znlive` pool, but AC1–AC3 failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` because `check.sh` line 36 forces `ZN_TEST_POOL=off`, nested `/usr/bin/sandbox-exec` returns `sandbox_apply: Operation not permitted`, and `sysctl(KERN_PROC_UID)` / `ps` return `Operation not permitted`.
- `./zn run --time 180 -- ./z-nile/check.sh --affected`: timed out at 180s (exit 124) because `trackerfmt` changes select 98 Go packages via `goaffected`; run with a larger time limit when finishing.

## 2026-12-24, c0570, step

### Decided and why
- Did not edit sequestered `check.sh`, `z-nile/lib/fence.sh` or any guard, and did not rerun the scratch copy: the earlier entry already proves AC1–AC3 pass unjailed; the open question is only where the jailed run can start.
- Did not run `./zn stop R0452`: under `./zn dispatch` the block goes to `$ZN_DISPATCH_DIR/questions.md`, and `./zn dispatch retry R0452` resumes this same layer.
- Wrote `.cache/dispatch/R0452/questions.md` Q1 (recommend: retry the dispatch from a plain, unsandboxed terminal).

### Done and left
- Done: `./zn sync` (to 8054a7403); `./zn check c0570` again from this Claude dispatch: AC4 PASS, AC1–AC3 FAIL with the same `signal-jail: ... refusing to start`.
- Left (unchanged from the earlier entry): `./zn check c0570` 4/4 from an unsandboxed parent, Verification log, `./zn finish c0570`, `./zn trace R0452`, `z-nile/check.sh --affected` (allow well over 180s), final review, `Ready to merge`.

### Key files
- `.trackers/z-nile/issues/active/c0570/check.sh` (line 36: `ZN_TEST_POOL=off` forces direct `sandbox-exec`)
- `z-nile/lib/fence.sh` (`_pickman_signal_jail_outer_confined` needs `sysctl KERN_PROC_UID`; direct path at the `sandbox-exec -p "$profile"` probe)
- `.cache/dispatch/R0452/questions.md`

### Tried and failed
- `./zn check c0570` in a Claude dispatch launched from an Antigravity `run_command` (`./zn dispatch retry R0452 --cli claude`): the child inherits agy's macOS sandbox, so `ps` is refused and `/usr/bin/sandbox-exec -p '(version 1)(allow default)' /usr/bin/true` exits 71 `sandbox_apply: Operation not permitted`. Same result with Claude Code's own tool sandbox disabled: the limit is the parent's, so switching CLI alone does not help; the dispatch must start from a plain terminal.

## 2026-12-24, c0570, step

### Decided and why
- Ran `./zn check c0570` with the updated `check.sh` (using the `znlive` pre-jailed test worker pool): passed 4/4 (`AC1`–`AC4`, exit 0, 7m5s), priming the `item-check c0570` proof cache (`7f930d79a2b8`).
- Committed the verification log in `c0570.md` and the `acceptance/watch.txt` (25 paths) generated by `./zn finish`.
- Did not unset `ZN_GO_TEST_CACHE=off` (set by the dispatch environment), did not edit any test timeout outside `c0570`'s scope, and did not skip preflight checks.
- Stopped and wrote `.cache/dispatch/R0452/questions.md` after 6 uncached `preflight static` runs hit shifting load-induced timeouts/latency flakes under machine load 52–84 on 18 CPUs while every one of the 98 Go packages passed across those runs.

### Done and left
- Done and committed on `R0452/1/c0570`:
  - `./zn check c0570`: `4/4 criteria passed` (AC1, AC2, AC3, AC4).
  - `c0570.md` verification log entry committed; `acceptance/watch.txt` (25) committed.
  - Sequestration check against `origin/main...HEAD` is empty (no edits to any `check.sh` or `acceptance/` spec).
  - Note: `origin/main:z-nile/settings.toml` has `mutants = "suspended"` and `lessons_harvest = "suspended"`.
- Left:
  - Pass `./zn finish c0570` once machine load drops or `ZN_GO_TEST_CACHE=off` is not forced, then `./zn trace R0452`, `z-nile/check.sh --affected`, final review (`layers: reviewed` / `risk: risky`), and `Ready to merge`.

### Key files
- `.trackers/z-nile/issues/active/c0570/c0570.md` (verification log appended)
- `.trackers/z-nile/issues/active/c0570/acceptance/watch.txt` (generated by `./zn finish`, committed)
- `.trackers/z-nile/issues/active/c0570/check.sh` (updated on `origin/main` to use `znlive` pool; now passes 4/4 inside agy sandbox)
- `.cache/dispatch/R0452/questions.md`

### Tried and failed
- `./zn finish c0570` (default, 7m23s): 91/98 passed (`cmd/znlive` passed in 34.9s); 7 timed out or hit latency limits (`cmd/zn`, `cmd/dispatch`, `eval`, `livecmd`, `porttest`, `trackerindex`, `trackerstate`).
- `./zn finish c0570` (default, 6m6s): 97/98 passed (all 7 above passed); only `cmd/znlive` failed (7 tests: `no answer in 2s`).
- `./zn finish c0570` (default, 3m42s): 97/98 passed; only `cmd/znlive` failed (`TestAutostartRaceOneDaemon`, `TestWriteRightAfterShutdown` iter 35).
- `./zn finish c0570` (default, 6m53s): 95/98 passed; `cmd/znlive`, `cmd/dispatch` (`stopped after 10s`), `livecmd` (exit 3) flaked.
- `GOFLAGS="-p=4" ./zn finish c0570` (5m40s): 97/98 passed (5–10x faster per package); only `cmd/znlive` failed (`TestWriteRightAfterShutdown` iter 7).
- `GOFLAGS="-p=2" ./zn finish c0570` (15m40s, load 73.5→83.7): 96/98 passed (`cmd/znlive` passed in 37.4s); only `porttest` (300s timeout) and `trackerindex` (p95 22.3ms > 5ms budget) failed.

## 2026-12-24, c0570, step

### Decided and why
- Passed `GOFLAGS="-p=4 -parallel=4" ./zn finish c0570` (all 98 Go packages, commit `c3fab6c611`) after one `-p=4` flake on `cmd/znlive` (2s timeout).
- Ran per-layer code review `review-001.md` (`gemini-4-neon-high`, `Verdict: changes`, F1–F5), fixed all 5 findings cleanly (`b15ebc38c`), appended all 5 to `harvest.md` (preserving `design-review-001`/`002`), and left `refute-001.md` out of the pre-finish commit because `./zn commit` refuses to stamp `refute-001.md` while unfinished.
- Did not touch `znlive` or attempt to bypass the outer macOS sandbox when `.cache/bin/znlive` replacement restarted daemon `pid 64740` with a sandboxed env (`can_sandbox: false`).
- Restored `results.txt` (deleted by the failed finish) so the working tree stays clean, and wrote `.cache/dispatch/R0452/questions.md`.

### Done and left
- Done and committed on `R0452/1/c0570`:
  - `review-001.md` (committed), F1–F5 fixes (`b15ebc38c`), `harvest.md` (appended review-001 F1–F5).
  - Verified green: `go test -count=1 ./internal/cmd/{query,approve,work,done,finish,checkdesign} ./internal/trackerfmt`, `gofmt -l z-nile/go`, `go run ./cmd/sigguard .`, `c0570 check.sh` 4/4 (`item-check aa30455f9e44`).
  - `preflight static` passed 97/98 in 212s (only `cmd/znlive` flaked on 2s timeout).
- Left:
  - Once `znlive` runs unsandboxed (`can_sandbox: true`), run `GOFLAGS="-p=4 -parallel=2" ./zn finish c0570`.
  - Write and commit `.trackers/z-nile/issues/active/c0570/refute-001.md` (draft at `.cache/.tmp/c0570-r1.E0hcqN/refute-001.md`; all 5 items `fixed b15ebc38c` with `consequences:`).
  - Run `./zn dispatch zz-review c0570 --mode code` (round 2), then trace, final review, and `Ready to merge`.

### Key files
- `.trackers/z-nile/issues/active/c0570/review-001.md`, `harvest.md`
- `z-nile/go/internal/cmd/query/{acceptance.go,acceptance_test.go,guesses.go}`
- `z-nile/go/internal/cmd/approve/{approve.go,plumbing.go,batch.go,gather.go,apply.go,place.go,land.go,acceptance_audit_test.go}`
- `z-nile/go/internal/cmd/work/{workread.go,acceptance_audit_test.go}`
- `.cache/.tmp/c0570-r1.E0hcqN/refute-001.md` (draft refute to restore and commit after `finish`)
- `.cache/dispatch/R0452/questions.md`

### Tried and failed
- `GOFLAGS="-p=4" ./zn finish c0570` (9m3s): 97/98 passed; `cmd/znlive` flaked on 2s reply timeout (`TestAppKeepsItsPortAcrossRestart`, `TestWriteRightAfterShutdown`).
- `GOFLAGS="-p=4 -parallel=4" ./zn finish c0570` (10m50s): PASSED 98/98 (`c3fab6c611`).
- After F1–F5 fixes, `GOFLAGS="-p=4 -parallel=4" ./zn finish c0570`: first hit transient `znlive pool-exec: refused error: context canceled` during daemon restart; second passed 97/98 in 212s (`cmd/znlive` 2s timeout flake: `TestAppAnotherPortRefused`, `TestWriteRightAfterShutdown`, `TestAppKeepsItsPortAcrossRestart`).
- `GOFLAGS="-p=4 -parallel=2" ./zn finish c0570`: `znlive pool-exec: refused error: context canceled`, then daemon `pid 64740` restarted from a sandboxed env (`can_sandbox: false` in `pool-status`), causing `signal-jail: signal confinement could not be enforced on macOS; refusing to start`.
