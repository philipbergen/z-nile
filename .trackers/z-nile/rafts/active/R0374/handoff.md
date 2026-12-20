## 2026-12-20, f0602, step

### Decided and why
- Implemented the full `f0602` design across `statebus`, new pure leaf `internal/optstack`, `stateutil/stackhold.go`, `guardutil.ReadyRecordsAll`, `deliveryutil`, `ready`, `rework`, `restack --cascade` (with `ErrRedCheck`, `oldBaseOverride`, and check-before-push), `stack` (moved to `wave_b.go` with `status` and human-only `resolve`), `boundcmd`, `done`, `approve`, `stageproof`, `trackerindex`, `livecmd/busindex.go`, `work --optimistic`, `cmd/zn/main.go`, and `live-cli.watch.txt`.
- In `work/workwalk.go` `decideNamed`: returned `ForRaft(*r, in.Issues)` when `r.StackHold != "" && r.Where == "active"` so `work next <held-raft>` waits naming `stack resolve` instead of walking down to the base raft.
- In `stateutil/stackhold.go`: included `Where: "done"` rafts in `ReadStackGraph` so landed bases are never marked derived-stopped, and read tracker state from `origin/main` so stale worktrees still enforce derived holds.
- Did NOT edit sequestered `.trackers/z-nile/issues/active/f0602/acceptance/stack_test.go`; escalated two fixture bugs to `$ZN_DISPATCH_DIR/questions.md` and kept PR #1508 in draft.

### Done and left
- Done: all 10 implementation steps built, `gofmt -l z-nile/go` empty, `go vet ./...` clean, 16/16 touched Go packages green (including `internal/modtest`, `internal/porttest`, `internal/livecmd`, `cmd/zn`), and unit tests added in `optstack_test.go`, `statebus_test.go`, `boundcmd_test.go`, and `work_test.go`.
- Done: `./zn check f0602` passed 5/7 ACs directly after the `decideNamed` fix (AC3, AC4, AC5, AC6, AC7); AC1 and AC2 both passed in a throwaway `.cache/` copy of `stack_test.go` with only the two fixture bugs patched (28.76s).
- Left: owner fixes the two fixture omissions in `stack_test.go` (see `questions.md`), then run `./zn check f0602` (7/7), `./zn finish f0602`, `z-nile/check.sh --affected` (note: check `TestHotListFallsBackInCleanDivergedLinkedWorktree` and `TestCollectHotParityWithCollect` under the jailed pool — both pass outside the jail in 0.6s/5.2s), `./zn trace R0374`, final review, and `./zn done R0374`.
- Note: host kernel zone `data.kalloc.1024` is at 7,663,402 elements (warn 5M, refuse 10M); reboot is due (d0426).

### Key files
- `z-nile/go/internal/optstack/{graph,hold,cascade,optstack_test}.go`
- `z-nile/go/internal/statebus/{types,stackhold,validate,sync,bus,statebus_test}.go`
- `z-nile/go/internal/cmd/stateutil/{stackhold,stophelper}.go`
- `z-nile/go/internal/cmd/{ready,rework,restack,stack,done,approve,work}/`
- `z-nile/go/internal/boundcmd/{boundcmd,boundcmd_test}.go`, `z-nile/go/internal/stageproof/approveland.go`, `z-nile/go/internal/trackerindex/{types,index}.go`, `z-nile/go/internal/livecmd/busindex.go`, `z-nile/go/cmd/zn/{main,wave_a3,wave_b,wave_a3_test}.go`, `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0602/acceptance/stack_test.go` (sequestered, NOT modified; lines 224–230 and 788–795)

### Tried and failed
- `./zn check f0602` AC1 failed because `stack_test.go`'s `newFixture` omits `z-nile/templates/raft/doc.md` (`no such file or directory`).
- `./zn check f0602` AC2 failed in its in-process `wire.Server` parity probe because `stack_test.go` calls `where.ClientSocket(liveDir)` on an unresolved macOS `/var/...` temp path while `stateutil.CallLiveIndex` resolves `filepath.EvalSymlinks` (`/private/var/...`), producing two different socket hashes (`zl-501-e5e997128483.sock` vs `zl-501-e31856deb75d.sock`).
- `z-nile/check.sh --affected` passed 108/110 Go packages (plus `gofmt` failed only on `work_test.go`, now formatted); `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`query`) and `TestCollectHotParityWithCollect` (`work`) failed inside the jailed pool run and passed immediately when run outside the pool (`0.626s`, `5.167s`).

## 2026-12-20, f0602, step

### Decided and why
- Applied the owner's approved Option A sequestration waiver (`answered-1.md`, 2026-12-19) to `.trackers/z-nile/issues/active/f0602/acceptance/stack_test.go` (lines 233 and 785/802-804) with zero production code changes, recorded the Verification log in `f0602.md`, and committed/pushed `22213f5d1f`.
- Root-caused the two `z-nile/check.sh --static` failures (`TestHotListFallsBackInCleanDivergedLinkedWorktree` and `TestCollectHotParityWithCollect`) as a pre-existing bug on `origin/main` (empty diff on `R0374`): `znlive pool-exec --kind signal` strips `ZN_LIVE_DIR`/`ZN_LIVE_ROOT` in `sanitizeSignalEnv`, then runs `zn live test-exec`, and `z-nile/go/cmd/zn/live_launcher.go:81-84` re-injects `ZN_LIVE_ROOT=<main>` and `ZN_LIVE_DIR=<main>/.cache/live` before `worker.go:193` execs `go test` with `os.Environ()`. Both tests append `"ZN_LIVE_DIR="+liveDir` after `gittest.Env(t, "ZN_LIVE=")` instead of passing it to `gittest.Env`, so `cli.EnvLookup` reads the real daemon path and fails.
- Did NOT edit `live_launcher.go`, `hotlist_test.go`, or `hot_parity_test.go` (outside `f0602`'s scope) and did NOT bypass `ZN_TEST_POOL` at `finish`/`done`; escalated to `$ZN_DISPATCH_DIR/questions.md` and left PR #1508 in draft.
- Cleaned up the staged `.trackers/z-nile/issues/active/f0602/acceptance/watch.txt` left by the aborted `./zn finish f0602`.

### Done and left
- Done: `./zn check f0602` passed 7/7 criteria (2m9s); `./zn promote-check R0374` exited 0 (`promote-check OK`); `./zn approve f0602 --check` exited 0; `gofmt`, `go vet`, `types`, `skills`, `agents parity`, and 108/110 Go packages passed in `./zn finish f0602`.
- Done: verified both failing tests pass with `ZN_TEST_POOL=off pickman_signal_jail --require` (`query`: 0.50s) and direct `go test` (`work`: 3.23s), and both fail inside `znlive pool-exec` with `ZN_LIVE_DIR=/Users/philipbergen/code/pickman/.cache/live` injected.
- Left: owner chooses Option A (separate defect PR on `main` fixing `live_launcher.go` + both tests), Option B (scope waiver to fix both tests / `live_launcher.go` in `R0374`), or Option C (`ZN_TEST_POOL=off` override); then run `./zn finish f0602`, `./zn trace R0374`, final review (`gemini-4-neon-high` via `./zn dispatch zz-review R0374 --mode final`), and `./zn done R0374`.
- Note: host kernel zone `data.kalloc.1024` reached `7,713,813` elements (warn 5M, refuse 10M); reboot is due (d0426).

### Key files
- `.trackers/z-nile/issues/active/f0602/acceptance/stack_test.go` (owner-waived 2-line fixture fix committed at `22213f5d1f`)
- `.trackers/z-nile/issues/active/f0602/f0602.md` (Verification log updated at `22213f5d1f`)
- `z-nile/go/cmd/zn/live_launcher.go` (lines 81-84, untouched on `R0374`)
- `z-nile/go/internal/cmd/query/hotlist_test.go` (lines 21, 98, untouched on `R0374`)
- `z-nile/go/internal/cmd/work/hot_parity_test.go` (lines 25, 176, untouched on `R0374`)
- `z-nile/go/internal/testpool/worker.go` (lines 193, 377-381, untouched on `R0374`)

### Tried and failed
- `./zn finish f0602` passed `f0602 check.sh` (7/7), `types`, `skills`, `agents parity`, `go format`, `go vet`, and 108/110 Go packages, then failed `preflight static` on `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`hits before=0 after=0`) and `TestCollectHotParityWithCollect` (`CollectHot(asked="") returned ok=false`) inside `znlive pool-exec`.
- Direct `znlive pool-exec` with `TMPDIR=/tmp` failed identically; a diagnostic probe confirmed `zn live test-exec` re-injects `ZN_LIVE_DIR=<main>/.cache/live` and the real daemon replies `why: this daemon has no hot tracker index`.
