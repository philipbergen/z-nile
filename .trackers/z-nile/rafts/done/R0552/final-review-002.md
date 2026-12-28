# Review 002: R0552 (final mode)
Inputs: commit 045111977f (fix commit f0e71c1eff), `git diff 38385eb56e..HEAD`, `git diff origin/main...HEAD -- .trackers/z-nile/issues/active/f0566/acceptance/`, `.trackers/z-nile/rafts/active/R0552/{final-review-001.md,final-refute-001.md,harvest.md}`

### F1 [high] `skipCategory("paused by owner")` returns `"owner"` instead of `"held"`, failing `TestBuildQueueFactsPauseAndLiveHintSkipped`
Where: `z-nile/go/internal/cmd/work/queuefacts.go:60-67`, `z-nile/go/internal/cmd/work/queuefacts_test.go:154-160`
Evidence: Running `go test -C z-nile/go -v ./internal/cmd/work -run TestBuildQueueFactsPauseAndLiveHintSkipped` fails: `queuefacts_test.go:159: expected paused R0002 in Skipped as held/paused by owner, got [{Unit:R0001 Category:held Why:is held} {Unit:R0002 Category:owner Why:paused by owner}]`. In `skipCategory` (`queuefacts.go:64`), `strings.Contains(lw, "owner")` matches `"paused by owner"` before line 66 checks `strings.Contains(lw, "paused")`.
Critique: Every per-unit paused item in `queue.json` is misclassified as `category: "owner"` instead of `"held"`, and the newly added test in `f0e71c1eff` breaks `go test ./internal/cmd/work` (`AC1` / `z-nile/check.sh`). Re-raising from Round 1 F1 because the fix was not verified by running `go test`.
Consequences: Checking `strings.Contains(lw, "held") || strings.Contains(lw, "paused")` before `strings.Contains(lw, "owner")` in `skipCategory` classifies `"paused by owner"` as `"held"` without changing `"questions.md"` / `"owner"` / `"human"` reasons that do not mention `"held"` or `"paused"`.
Recommendation: Reorder the switch in `skipCategory` (`z-nile/go/internal/cmd/work/queuefacts.go:60-67`) so the `"held"` / `"paused"` case precedes the `"owner"` case, and run `go test -C z-nile/go ./internal/cmd/work` to confirm `TestBuildQueueFactsPauseAndLiveHintSkipped` passes.
Erred: zz-execute
Upstream: none

### F2 [high] New unit tests `TestQueueEndpointValidationAndSafety` and `TestTrailEndpointValidationAndSafety` fail with HTTP 403 due to missing `Host`/`Port` setup
Where: `z-nile/go/internal/web/queue_test.go:18-26`, `z-nile/go/internal/web/trail_test.go:17-24`
Evidence: Running `go test -C z-nile/go -v ./internal/web -run 'TestQueueEndpointValidationAndSafety|TestTrailEndpointValidationAndSafety'` fails both tests immediately: `queue_test.go:25: absent: code=403 body=the app answers only to Host 127.0.0.1:PORT or localhost:PORT of its own port` and `trail_test.go:23: invalid id: code=403, want 400`. Both tests instantiate `&Handler{...}` with `Port: 0` and issue `httptest.NewRequest` (default `Host: example.com`), so `Handler.ServeHTTP`'s DNS-rebinding guard rejects every request with `403` before reaching `queue()` or `trail()`.
Critique: Both test files added for Round 1 F4 break `go test ./internal/web` (`AC1` / `z-nile/check.sh`) and currently exercise none of the `O_NOFOLLOW`, size-cap, JSON-validation, or ETag/304 branches they were written to cover.
Consequences: Setting a non-zero `Port` on `&Handler{Port: 12345, ...}` and setting `req.Host = "127.0.0.1:12345"` on every `httptest.NewRequest` (matching `approvals_test.go` and `actions_test.go`) satisfies the Host guard so every test branch runs against `queue()` and `trail()`.
Recommendation: Set `Port` on each `Handler` and `req.Host = "127.0.0.1:12345"` on every test request in `z-nile/go/internal/web/queue_test.go` and `z-nile/go/internal/web/trail_test.go`, and verify `go test -C z-nile/go ./internal/web` passes.
Erred: zz-execute
Upstream: none

### F3 [high] River-card `"Release claim"` / `"Stop raft"` button is intercepted by `.gv-node[data-node-id]`, and `refreshQueueFacts` never repaints river cards
Where: `z-nile/app/live.js:2494-2512,4655-4662,5212-5260`
Evidence: Commit `f0e71c1eff` renders `<div class="gv-node-claim"><button ... data-owner-act="claim-release" ...>` inside `<article class="gv-node" data-node-id="...">` (`live.js:2497,2506,2512`). In the document click handler, `const nodeEl = e.target.closest(".gv-node[data-node-id]")` (`live.js:5212-5220`) matches first and returns after opening the sidepane, before `const owBtn = e.target.closest("[data-owner-act]")` (`live.js:5241`) is ever reached; clicking the river-card claim button therefore never sends `POST /api/claims/release`. In addition, `refreshQueueFacts()` (`live.js:4655-4662`) only calls `paintRunControlsSlot()` and `paintSidepaneRunSlot()`, never repainting the river, so `expired`/`orphaned` claim chips from `/api/queue` do not appear on river cards after async load or SSE `facts:queue` refreshes until an unrelated repaint occurs.
Critique: Both parts of the Round 1 F2 river-card claim fix fail at runtime: the owner release/stop button on river cards is dead, and `queue.json`-sourced stale badges on river cards do not appear when `/api/queue` resolves.
Consequences: Checking `[data-owner-act]` before `.gv-node[data-node-id]` (or skipping the `nodeEl` branch when `e.target.closest("[data-owner-act]")` is present) lets river-card owner buttons fire without changing normal card click-to-open-sidepane behavior; repainting God View (`if (isGodPage()) paintGod(true);`) in `refreshQueueFacts` updates river-card claim chips as soon as queue facts arrive.
Recommendation: In `z-nile/app/live.js`, dispatch `[data-owner-act]` before `.gv-node[data-node-id]` (or guard `nodeEl` with `!e.target.closest("[data-owner-act]")`), and call `if (isGodPage()) paintGod(true);` when `refreshQueueFacts` receives new queue facts. Verify `godview-run-controls.test.mjs` and `app-surfaces.node.js` remain green.
Erred: zz-execute
Upstream: none

### F4 [high] `trace.md` is stale because `f0e71c1eff` landed after `f0566`'s finish commit `1dc733aeba`
Where: `.trackers/z-nile/rafts/active/R0552/trace.md`
Evidence: `./zn trace R0552` exits 1 with `f0566 is not finished: zn finish f0566`, and `./zn trace R0552 --check --file .../trace.md` fails with `row Commit, commit: table is stale (table names commit f0e71c1effc5d79eb91fc3229859b471778739ed, but top layer finish commit is 1dc733aeba07e80961190d823c274e5e7d65e9bd)` (while `trace-001.md` at `1dc733aeba` fails with `commit f0e71c1effc5 added to R0552/1/f0566 after trace.md`).
Critique: Commit `f0e71c1eff` modified Go and JS source files after `f0566` was finished without re-running `zn finish f0566`, leaving the finish record and `trace.md` stale.
Consequences: Re-running `./zn finish f0566` after fixing F1–F3 updates the top layer finish commit and proof so `./zn trace R0552 --check` passes.
Recommendation: After fixing F1–F3 and verifying tests pass, re-run `./zn finish f0566` so the layer finish commit matches HEAD and `./zn trace R0552 --check` passes cleanly.
Erred: zz-execute
Upstream: none

## Round 1 resolution summary
- **F1**: Partially fixed (`live` `status` / `LiveSnapshot` / `work` pause wiring added), re-raised as Round 2 F1 (`skipCategory` misclassifies `"paused by owner"` as `"owner"` and fails `TestBuildQueueFactsPauseAndLiveHintSkipped`).
- **F2**: Partially fixed (`QF.open` toggle works; `AC3` and `app-surfaces.node.js` pass), re-raised as Round 2 F3 (river-card `claim-release` button intercepted by `.gv-node[data-node-id]` and `refreshQueueFacts` does not repaint river cards).
- **F3**: Accepted (fixed in `f0e71c1eff`; `baseIn` preserves `liveHints` in `Queue(baseIn)` without leaking `"simulated"` claims).
- **F4**: Partially fixed (`savePausedState` error return, `TestPauseResumeAndRestore`, and `TestOwnerReleaseRefusesAgentEnv` pass), re-raised as Round 2 F2 (`queue_test.go` and `trail_test.go` fail with HTTP 403).
- **F5**: Accepted (fixed in `f0e71c1eff`; duplicate paint calls, redundant `RefreshQueue`, and unused helpers removed).

## Acceptance audit
Acceptance audit: f0566 pass — acceptance/godview-run-controls.test.mjs (unchanged since Round 1; G6, G7 minimal selector and harness querySelector adaptations preserving AC3 invariants)
Acceptance audit: f0566 pass — acceptance/workers_claims_spawn_test.go (unchanged since Round 1; G8, G9, G10 minimal throwaway-fixture environment adaptations copying fence.sh and adding .gitignore and idea-review-001.md while preserving AC2 invariants)

## Judged criteria (final mode)
- none (f0566 defines no Judged criteria; OC1 is Observed)

Verdict: changes
