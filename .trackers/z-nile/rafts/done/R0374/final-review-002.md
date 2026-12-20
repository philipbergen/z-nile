# Review 002: R0374 (final mode)
Inputs: HEAD `2b03890816` (`R0374: trace skeleton (round 2)`), finished layer `1a8c8c7bc7` (`f0602`), `origin/main` `b1dca4c89`, round-1 layer `7180a8bb59`; `git diff 7180a8bb59..1a8c8c7bc7`, `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0374/{final-review-001.md,final-refute-001.md,harvest.md,trace.md,R0374.md}`; `.trackers/z-nile/issues/active/f0602/{f0602.md,check.sh}`; `taste.md`.

## Round 1 answers checked
- **F1 (remote fetch & fail-closed holds)**: `ReadEffectiveHoldsWithOpts` and fail-closed checks in `done.go`, `ready.go`, `approve/land.go`, `approve/apply.go`, `stack/stack.go`, `work/workread.go`, and `work/hot.go` are real and verified by `TestReadEffectiveHoldsRemoteFetchAndCorruptFailClosed`. However, wiring `fetchStackHold = cli.HasOrigin(...)` inside `approve/gather.go:711` broke `approve.RefreshAll`'s documented "without fetching" contract and offline `approve --queue` (raised below as F3).
- **F2 (`boundcmd` & `stack.Run` alignment)**: Added `"--action"` to `valuedOpts`, switched `boundcmd` to `has["resolve"] && !has["--help"]`, and added a flag loop in `stack.Run`. However, the new `if a == "--" { break }` and `--action=` handling in `stack.go:99-122` paired with `boundcmd.go:208-226` leaves concrete `-- --help` guard bypasses and `--action=` misparsing (raised below as F1).
- **F3 (`workwalk.go` `decideOptimistic`)**: Closed. Verified `Kept`/`keptIssues` scoping, pre-loop `EffectiveHolds`, `iss != nil` closed-dep rejection, empty/`Questions`/`Block`/`BlockOn`/`ReadyWhy` candidate filters, and `TestOptimisticScopeCandidatesAndDerivedHold`.
- **F4 (`restack --cascade`)**: `persistCascadeHolds` error propagation, `rollbackDeferred` on red raft check, and moving the base-health check before `r.start(raft)` are real and verified by `TestRestackCascadeRefusesUnhealthyBaseBeforeMutating`. However, moving `ReadStackGraph(..., false)` before `r.start(raft)` without fetching `origin` first causes `runCascade` to evaluate base health and `PlanCascade` against stale `origin/main` and `origin/<layer>` refs (raised below as F2).
- **F5 (`ReadStackGraph` & `applyStackHolds` performance)**: Closed. Verified tracker-root-scoped `ls-tree`, opt-in `includeFinished`, and `in.Rafts`-based `applyStackHolds` preserving `Collect`/`CollectHot` parity.
- **F6 (`ValidateResolveAction` ancestor hold refusal on `continue`)**: Closed. Verified ancestor-hold refusal in `optstack/hold.go:182-186` and unit cases in `optstack_test.go`.
- **F7 (dead `pendingState` & fast unit tests)**: Closed. Removed `runner.pendingState` and added unit tests in `stageproof_test.go`, `ready_test.go`, `restack_test.go`, `stateutil/stackhold_test.go`, `boundcmd_test.go`, `stack_test.go`, `work_test.go`, and `optstack_test.go`.
- **Verification runs**: `./zn check f0602` exited 0 (`proof-cache: hit item-check f0602 (b7538575a024)`), `go test -count=1` across all 11 modified packages + `go vet ./...` + `gofmt -l` passed, `z-nile/check.sh --affected` exited 0 (`GATE PASSED (affected)`, 927.4s; 21/21 guard Luau specs passed), `./zn trace R0374 --check` exited 0 (`ok: R0374`) after updating `trace.md`, and sequestration diff remains unchanged (`M stack_test.go` per owner Option A waiver in `answered-1.md`, `A watch.txt`).

### F1 [high] New `stack.Run` flag loop (`if a == "--" { break }`) and `boundcmd.go` allow `-- --help` to bypass the `stack resolve` hook guard, and `--action=` is misparsed
Where: `z-nile/go/internal/cmd/stack/stack.go:99-122`; `z-nile/go/internal/boundcmd/boundcmd.go:208-226`
Evidence:
1. `stack.go:105-107` breaks out of the new `--help` / unknown-flag scan when it sees `"--"`, then calls `cli.ParseFlags(args, map[string]bool{"--action": true})` (`stack.go:122`). `cli.ParseFlags` (`cli/flags.go:46-65`) does not implement `"--"` as end-of-options; it treats `"--"` as an unknown valued option and consumes the next token (`opts["--"] = ["--help"]`). Meanwhile `boundcmd.go:208-226` (`terminalForm`) does not stop recording flags after `"--"`, so `has["--help"]` becomes `true`.
2. Concrete bypass 1: `./zn stack resolve R0020 --action continue -- --help`.
   - `boundcmd.Check`: `has["resolve"]` is `true` and `has["--help"]` is `true` -> `terminalForm` returns `false` -> `OK: true` (ALLOWED).
   - `stack.Run`: breaks at `"--"`, `cli.ParseFlags` produces `pos = ["resolve", "R0020"]`, `flagOpts["--action"] = ["continue"]`, `flagOpts["--"] = ["--help"]`, and dispatches `runResolve(ctx, e, "R0020", "continue")`.
3. Concrete bypass 2: `./zn stack -- --help resolve R0020 --action continue`.
   - `boundcmd.Check`: `has["--help"]` is `true` -> `OK: true` (ALLOWED).
   - `stack.Run`: breaks at `"--"`, `cli.ParseFlags` consumes `"--"` and `"--help"` into `flagOpts["--"]`, leaves `pos = ["resolve", "R0020"]` and `flagOpts["--action"] = ["continue"]`, and dispatches `runResolve(ctx, e, "R0020", "continue")`.
4. `stack.go:115-116` also explicitly whitelists `strings.HasPrefix(a, "--action=")`, but `cli.ParseFlags` does not split `=` flags: `./zn stack resolve R0020 --action=continue` leaves `flagOpts["--action"]` empty (failing with usage), and `./zn stack --action=continue resolve R0020` consumes `"resolve"` as the value of `flagOpts["--action=continue"]`.
Critique: Simply deleting `if a == "--" { break }` from `stack.go` leaves `boundcmd.Check` approving `-- --help` commands in the hook (and leaves `--action=` broken in `stack.Run`); fixing only `boundcmd.go` leaves `stack.Run`'s flag validator disagreeing with `cli.ParseFlags`.
Consequences: Parsing `stack.Run`'s flags in one single pass (rejecting `"--"` and any unknown `-*` flag, handling `--help`/`-h`, `--action <v>`, and `--action=<v>` consistently without `cli.ParseFlags`) and stopping flag recognition after `"--"` in `boundcmd.go` (`terminalForm`) ensures the hook and CLI agree on every argument shape.
Recommendation:
1. In `z-nile/go/internal/cmd/stack/stack.go:99-145`: parse `args` in one loop (removing `if a == "--" { break }` and the `cli.ParseFlags` call) that prints usage and returns `0` on `--help`/`-h`, parses `--action <val>` (failing if value is missing) and `--action=<val>`, rejects any other `strings.HasPrefix(a, "-")` (including `"--"`) with exit 1, and collects positional arguments into `pos`.
2. In `z-nile/go/internal/boundcmd/boundcmd.go:208-226`: track `afterDash := false` on `w == "--"` so tokens starting with `"-"` after `"--"` (such as `"--help"`) are never inserted into `has` (while non-flag words like `"resolve"` still are).
3. Add negative unit tests in `boundcmd_test.go` asserting `./zn stack resolve R0020 --action continue -- --help` and `./zn stack -- --help resolve R0020 --action continue` are refused (`!got.OK`), and in `stack_test.go` asserting both exit 1 with an unknown-flag error before reaching `runResolve` and verifying `--action=continue` parses cleanly (hitting the non-TTY/agent guard rather than usage).
Erred: zz-execute
Upstream: none

### F2 [high] `restack --cascade` now calls `ReadStackGraph(..., false)` before `r.start(raft)` fetches `origin`, evaluating base health and `PlanCascade` on stale refs
Where: `z-nile/go/internal/cmd/restack/restack.go:991-1012`
Evidence:
Round 2 moved `nodes, err := stateutil.ReadStackGraph(r.ctx, r.e, r.tracker, false)` ahead of `r.start(raft)` (`restack.go:992-1011`) and reused the pre-fetch `nodes` slice in `optstack.PlanCascade(nodes, raft.ID)` at line 1011. In round 1, `r.start(raft)` executed `git fetch --quiet origin` (line 684) before `ReadStackGraph` ran.
1. Concrete failing scenario 1 (missed stacked child): Clone A (or another host) readies `R0020 --on R0010 --optimistic` on `origin/main`. Clone B (whose local `origin/main` predates `R0020`) runs `./zn restack R0010 --cascade`. `ReadStackGraph(..., false)` reads stale `origin/main` (without `R0020`), `r.start(R0010)` fetches `origin` and force-pushes `R0010`'s new tip, and then `optstack.PlanCascade(nodes, "R0010")` runs on the pre-fetch `nodes` slice — printing `cascade: no rafts stacked on R0010` and silently leaving `R0020` un-restacked and unheld.
2. Concrete failing scenario 2 (stale base health): If another clone published `rework.md` on `R0010` to `origin/main` or pushed `R0010`'s finished layer branch to `origin`, the pre-`start` `HasOpenRework` and `AllFinished` checks inspect stale `origin/main` and `origin/<layer>` refs and either mutate/push an open-rework base or falsely refuse a finished base.
Critique: Passing `fetch=true` to `ReadStackGraph` only runs `git fetch --quiet origin main` (`stackhold.go:35`), which refreshes `origin/main` but does not refresh `origin/<layer>` branches read by `raftAllLayersFinished` (`includeFinished=true`).
Consequences: Running `git fetch --quiet origin` (when `cli.HasOrigin` is true, returning `deliveryutil.GitFailure` on error, matching `r.start` line 684) at the start of `runCascade` before `ReadStackGraph` refreshes both `origin/main` and `origin/<layer>` refs without mutating any local branch if the base-health check refuses.
Recommendation:
1. In `z-nile/go/internal/cmd/restack/restack.go` `runCascade` (before line 992): when `cli.HasOrigin(r.ctx, r.e.RepoRoot, r.e.Environ)` is true, run `cli.GitRun(r.ctx, r.e.RepoRoot, r.e.Environ, "fetch", "--quiet", "origin")` and return `deliveryutil.GitFailure` on failure before calling `stateutil.ReadStackGraph(r.ctx, r.e, r.tracker, false)`.
2. Add a test in `restack_test.go` where a second clone pushes a new `rework.md` (or stacked child) on `origin/main` after the worktree clone was created, verifying `./zn restack <base> --cascade` fetches `origin` before checking base health and refuses without mutating `<base>`.
Erred: zz-execute
Upstream: zz-review

### F3 [medium] `approve/gather.go:711` unconditionally fetches `refs/zn/state/stack-hold` from `origin`, breaking `approve.RefreshAll`'s "without fetching" contract and offline `approve --queue`
Where: `z-nile/go/internal/cmd/approve/gather.go:711-714`; `z-nile/go/internal/cmd/approve/walk.go:341-357,412-430`
Evidence:
`gather()` has exactly two callers:
- `approve.RefreshAll` (`walk.go:412-430`, wired into `board.RefreshMainCheckout` via `board.Deps{RefreshApprovals: approve.Refresh}` in `wave_b4.go:16` and `sync/sync.go:246,253`), whose explicit contract is `// RefreshAll writes the approval facts of every project of the checkout at root, without fetching`.
- `writeRun` (`walk.go:341-357`, `./zn approve --queue`), whose `c.fetchMain()` (`walk.go:370`) is explicitly best-effort (`// fetchMain brings origin/main up to date, best effort: without the network the last known one is judged`).
Because round 2 changed `gather.go:711` to pass `fetchStackHold = cli.HasOrigin(...)` and return `herr`:
1. Every `RefreshAll` call in a clone with `origin` now performs a network `git fetch origin +refs/zn/state/stack-hold:...`, violating `RefreshAll`'s documented contract and `taste.md` (`Keep everyday commands offline and fast; reach the network only when asked (2026-11-16, c0249)`).
2. When offline or `origin` is unreachable, both `RefreshAll` and `./zn approve --queue` hard-fail with `fetch stack holds: ...` instead of evaluating last-known refs.
Critique: Simply ignoring `herr` in `gather.go` would re-introduce round-1 F1's fail-open bug on corrupt `refs/zn/state/stack-hold` blobs; keeping the fetch inside `gather.go` breaks `RefreshAll` and offline `--queue`.
Consequences: Keeping `gather.go:711` strictly offline (`fetchStackHold = false`) while still returning `herr != nil` preserves fail-closed validation on corrupt local/remote-tracking `stack-hold` refs and restores `RefreshAll`'s offline contract; moving the best-effort `FetchRemoteChannels(ChannelStackHold)` call into `writeRun` alongside `c.fetchMain()` keeps online `./zn approve --queue` fresh across two clones without breaking offline queues.
Recommendation:
1. In `z-nile/go/internal/cmd/approve/gather.go:711`: pass `fetchStackHold = false` to `stateutil.ReadEffectiveHoldsWithOpts(g.ctx, g.env, g.tracker, false, false, false)` while keeping `if herr != nil { return nil, herr }`.
2. In `z-nile/go/internal/cmd/approve/walk.go:341-346` (`writeRun`): when `cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ)` is true, run `_ = stateutil.NewBus(c.env).FetchRemoteChannels(c.ctx, statebus.ChannelStackHold)` best-effort right alongside `c.fetchMain()`.
3. Add a unit test in `approve_test.go` with an unreachable `origin` URL verifying `RefreshAll` succeeds without fetching (and still returns an error when `refs/zn/state/stack-hold` holds a corrupt record).
Erred: zz-review
Upstream: none

## Judged criteria (final mode)
- (none)

Verdict: changes
