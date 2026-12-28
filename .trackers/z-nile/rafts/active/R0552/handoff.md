## 2026-12-27, f0566, step

### Decided and why
- Built all of `f0566` on `R0552/1/f0566` following the design exactly: pure `BuildQueueFacts`/`ClassifyClaim` in `internal/cmd/work/queuefacts.go`, cycle-free `livefacts.RefreshQueue` wired via `cmd/zn/queue_wire.go` and called from `board.refreshFacts`, `zn release <id> --owner-release` + `boundcmd` refusal, global/per-unit `pause`/`resume` in `internal/live/` persisted to `<liveDir>/paused.json`, `GET /api/queue`, `GET /api/trail/<id>`, `POST /api/claims/release`, `POST /api/workers/spawn`, `POST /api/run/control`, and live `god.run-controls` + `god.sidepane-run` in `z-nile/app/live.js` (deleting both `<script data-mock>` blocks in `z-nile/app/index.html`).
- Recorded minimal acceptance/harness adaptations as guesses `G6`–`G10` in `.trackers/z-nile/issues/active/f0566/guesses.md`:
  - `G6`/`G7`: `acceptance/godview-run-controls.test.mjs` selector for rolled-in raft member `c0010` (line 173) and `querySelector` instead of truthy `elOf` EMPTY div (lines 188, 195).
  - `G8`–`G10`: `acceptance/workers_claims_spawn_test.go` fixture copies `z-nile/lib/fence.sh`, adds `.gitignore` for `.cache/` and `prompt.md`, and adds `idea-review-001.md` beside `c0001`.
- Added `opts.fetch` forwarding in `z-nile/tests/tooling/app-page-harness.js`.
- Fixed `internal/modtest` findings: added `t.Parallel()` to `queuefacts_test.go`, removed literal `.cache/dispatch` from `web.go` comment, and added `internal/livecmd/appd.go` to `z-nile/tests/lib/cachepaths.luau`.

### Done and left
- Done:
  - `./zn check f0566` passed 4/4 (AC1, AC2, AC3, AC4) in task-287 and again during `./zn finish f0566` in task-294.
  - `preflight static` passed: `types`, `skills`, `lessons` (suspended), `hooks`, `agents parity`, `app page` (worst contrast 5.72), `gofmt`, `go vet`, `go build (znlive)`, `go build (zn)`.
  - `go test -count=1 ./cmd/zn ./internal/modtest ./internal/web ./internal/live ./internal/boundcmd ./internal/cmd/livefacts` passed, and after the modtest fixes `TestEveryTestIsParallelOrSaysWhy`, `TestZnGuardsTwin`, `TestClassifyClaim`, and `TestBuildQueueFactsOrderAndClaims` all passed.
  - Verification log updated and committed on `R0552/1/f0566` (draft PR #1702).
- Left:
  - Re-run `./zn finish f0566` from an environment where `znlive pool-status` reports `"can_sandbox":true` (or where `/usr/bin/sandbox-exec` works).
  - Run `./zn trace R0552`, final review (including `Acceptance audit:` for `G6`–`G10`), `zn approve f0566` (guesses `G6`–`G10`), and `./zn done R0552`.

### Key files
- `z-nile/go/internal/cmd/work/queuefacts.go`, `queuefacts_test.go`
- `z-nile/go/internal/cmd/livefacts/queuefacts.go`, `z-nile/go/cmd/zn/queue_wire.go`, `z-nile/go/internal/cmd/board/board.go`
- `z-nile/go/internal/cmd/release/release.go`, `z-nile/go/internal/boundcmd/boundcmd.go`
- `z-nile/go/internal/live/{types,core,ops}.go`, `z-nile/go/internal/livecmd/{appd,engine,serve,owner_test}.go`
- `z-nile/go/internal/web/{web,approvals,actions,queue,trail,approvals_test,actions_test}.go`
- `z-nile/app/{index.html,live.js}`, `z-nile/tests/tooling/{app-page-harness.js,live-cli.watch.txt}`, `z-nile/tests/lib/cachepaths.luau`
- `z-nile/skills/zz-rules/SKILL.md`
- `.trackers/z-nile/issues/active/f0566/{f0566.md,guesses.md,acceptance/godview-run-controls.test.mjs,acceptance/workers_claims_spawn_test.go}`

### Tried and failed
- First `./zn finish f0566` (task-294): AC1–AC4 and all static checks passed, then `go test (z-nile/go)` failed at 172.7s with `znlive pool-exec: refused error: context canceled`.
- Second and third `./zn finish f0566` (task-318 and retry): AC3 passed, while AC1, AC2, and AC4 were refused by `signal-jail` because `/usr/bin/sandbox-exec` returned `sandbox_apply: Operation not permitted` inside this outer sandbox and the shared `znlive` daemon now reports `"can_sandbox":false`.

## 2026-12-27, f0566, step

### Decided and why
- Dispatched both allowed final review rounds (`final-review-001.md` and delta-only `final-review-002.md`) on `gemini-4-neon-medium`; both passed `lessons --check-review` and audited `acceptance/` adaptations (`G6`–`G10`) as `pass`.
- Fixed all code findings from round 1 (`f0e71c1eff`: F1–F5) and round 2 (`52d2f84637`: F1 `skipCategory` order, F2 `Handler.Addr` + `r.Host` in `queue_test.go`/`trail_test.go`, F3 `!e.target.closest("[data-owner-act]")` guard + `paintGod(true)` in `refreshQueueFacts`).
- Recorded `final-review-002 F4` under `## Open to the human` in `R0552.md` with `Escape: host` because max final review rounds (2/2) settled and this outer sandbox blocks `signal-jail` / `sandbox-exec`.

### Done and left
- Done:
  - `final-review-001.md`, `final-refute-001.md`, `final-review-002.md`, `final-refute-002.md`, `harvest.md`, and `trace.md` committed on `R0552/1/f0566`.
  - Round 1 F3 and F5 accepted in round 2; round 2 F1–F3 fixed in `52d2f84637`.
  - `gofmt -l`, `go vet ./...`, `go build ./cmd/zn ./cmd/znlive`, `AC3` (`godview-run-controls.test.mjs`, 1/1), and `app-surfaces.node.js` all passed.
  - `promote-check R0552` passed.
- Left:
  - From a host environment where `sandbox-exec` works (`znlive pool-status` reports `"can_sandbox":true`), run `go test` on `./internal/cmd/work ./internal/web ./internal/live ./internal/cmd/release`, re-run `./zn finish f0566`, regenerate `./zn trace R0552`, approve `f0566` guesses `G6`–`G10`, resolve `## Open to the human`, and run `./zn done R0552`.

### Key files
- `.trackers/z-nile/rafts/active/R0552/{R0552.md,final-review-001.md,final-refute-001.md,final-review-002.md,final-refute-002.md,harvest.md,trace.md,handoff.md}`
- `z-nile/go/internal/cmd/work/{work.go,workpick.go,workwalk.go,workerlive.go,queuefacts.go,queuefacts_test.go}`
- `z-nile/go/internal/cmd/stateutil/livesnapshot.go`
- `z-nile/go/internal/cmd/livefacts/queuefacts.go`, `z-nile/go/internal/cmd/release/{release.go,release_test.go}`
- `z-nile/go/internal/live/{ops.go,live_test.go}`, `z-nile/go/internal/livecmd/engine.go`
- `z-nile/go/internal/web/{queue_test.go,trail_test.go}`
- `z-nile/app/live.js`

### Tried and failed
- `pickman_signal_jail -- /usr/bin/true` in this outer sandbox: failed (`signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals)`).
- `./zn live pool-status`: returned `"can_sandbox":false`.
