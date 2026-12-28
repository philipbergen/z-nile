# Review 001: R0552 (final mode)
Inputs: commit cc5662e315 (layer 1dc733aeba), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0552/R0552.md`, `.trackers/z-nile/issues/active/f0566/{f0566.md,guesses.md,decisions.md,check.sh,acceptance/*}`, `taste.md`

### F1 [high] `zn work next` never consults daemon pause state (`paused` / `paused_units`), leaving Pause and Stop ineffective for workers
Where: `z-nile/go/internal/cmd/work/cmd.go:475-531`, `z-nile/go/internal/cmd/work/workerlive.go:286-335`, `z-nile/go/internal/cmd/work/queuefacts.go:95-175`
Evidence: `f0566.md` Design requires `internal/cmd/work/{cmd,workerlive}.go` to honor the daemon pause flag (global + per-unit) so paused picks return `"wait"` (Architecture diagram, Section 4, Behavioural Rule R6, and Producer/Consumer Matrix). Neither `cmd.go` nor `workerlive.go` was modified in `git diff origin/main...HEAD`, and `grep -rn "Paused\|paused" z-nile/go/internal/cmd/work/` shows zero reads of daemon pause state. Clicking Pause or Stop in God View sets `paused: true` (or adds a unit to `paused_units`) in `live.Core` and writes `<liveDir>/paused.json`, yet `./zn work next` continues picking and claiming paused work as if unpaused.
Critique: Pause and Stop are core run-control actions from the 2026-12-15 Scope decision; without `work next` honoring them, Pause only flips a UI badge while workers keep claiming work. The author will be tempted to add a quick `if snap.Paused { return wait }` in `cmd.go` and ignore per-unit `paused_units` or `BuildQueueFacts`.
Consequences: Per-unit pause must also skip the paused unit cleanly without halting other units, and `BuildQueueFacts` must see the same pause state so `GET /api/queue` agrees with unnamed `./zn work next` (surfacing paused units in `Skipped` under `category: "held"` with `"paused by owner"`). Named `zn work next <id>` vs unnamed `zn work next` must be handled consistently with R6.
Recommendation: Wire daemon snapshot pause state (`snap.Paused` and `snap.PausedUnits`) into `z-nile/go/internal/cmd/work/workerlive.go` (and `work.Input` / `Decide` / `Queue` / `BuildQueueFacts`): return `Action: "wait"`, `Why: "paused by owner"` when globally paused on unnamed picks, skip units in `PausedUnits` with `why: "paused by owner"` in `Queue(in)` / `BuildQueueFacts.Skipped`, and add unit tests in `z-nile/go/internal/cmd/work/` covering global pause, per-unit pause, and resume.
Erred: zz-execute
Upstream: z-design

### F2 [high] God View leaves the Queue & Skipped drawer unreachable when no stale claims exist (`QF.open` has no toggle) and omits silent/expired claim badges on Running river cards
Where: `z-nile/app/live.js:4634,4771-4787` and Running river card renderer in `z-nile/app/live.js`
Evidence: In `z-nile/app/live.js:4634`, `QF.open` is initialized to `false` and read at line 4771 (`if (QF.open || stale.length > 0)`), but no control or event handler anywhere in `live.js` ever toggles `QF.open`. Whenever `stale.length === 0`, the operator cannot view `Next up` (`next_picks`) or `Skipped` (`skipped`) in God View at all. In addition, `f0566.md` Solution and Design §5 specify that Running river cards display worker liveness badges and highlight `silent` / `expired` / `orphaned` claims with WCAG 2.1 AA chips and owner-only `"Release claim"` / `"Stop raft"` actions, whereas the diff only updates `god.run-controls` and `god.sidepane-run`.
Critique: The primary user-facing outcome of `f0566` is seeing real `./zn work` queue ordering and silent/expired claim visibility directly in God View. Hiding `Next up` / `Skipped` behind an unwired boolean makes the queue panel inaccessible in normal operation, and omitting river-card liveness/stale badges leaves Running cards unchanged. A hasty fix might render the drawer permanently expanded, cluttering the toolbar, or add an unescaped badge inside an existing card `<button>`/`<a>` (creating nested interactive elements).
Consequences: Adding a non-owner toggle button (e.g. `data-gv-act="queue-toggle"`) lets both read-only and owner users expand/collapse the Queue & Skipped drawer without requiring an owner token; adding claim badges and owner-only release actions to Running river cards must avoid nested `<a>`/`<button>` tags and keep contrast >= 4.5:1 with zero purple (verified by `app-surfaces.node.js`).
Recommendation: Add a toggle button in `renderRunControlsSlot` (available in both read-only and owner modes) that flips `QF.open` and repaints `god.run-controls`, and render worker liveness + `silent`/`expired`/`orphaned` claim chips (plus owner-only `"Release claim"` / `"Stop raft"` action, outside any `<a>` link) on Running river cards in `z-nile/app/live.js`. Add assertions in a node unit test or `app-live.node.js` verifying queue toggle and river-card stale badges.
Erred: zz-execute
Upstream: z-design

### F3 [medium] `BuildQueueFacts` passes unmerged `in` (without `liveHints`) to `Queue(in)`, dropping live-held units from `Skipped`
Where: `z-nile/go/internal/cmd/work/queuefacts.go:105-128,161`
Evidence: Lines 105–128 merge `liveHints` into `simClaims` and run iterative `Decide(sim)` against `simClaims`, but line 161 calls `queueLines := Queue(in)` with the original `in` (whose `in.Claims` lacks `liveHints`). Any unit held only in `liveHints` is excluded from `NextPicks` by `Decide(sim)` yet omitted from `Skipped` by `Queue(in)`.
Critique: Live worker claims are the primary reason units are skipped in `zn work queue`; passing unmerged `in` causes `next_picks` and `skipped` in `queue.json` to disagree whenever live hints are supplied separately from `in.Claims`. The author will be tempted to pass `sim` (after the loop), which would pollute `Queue(sim)` with `"simulated"` claims.
Consequences: Cloning `in` once with `baseClaims` (the union of `in.Claims` and `liveHints`, before the simulation loop mutates `sim.Claims`) keeps `Queue` accurate without leaking `"simulated"` entries.
Recommendation: Snapshot `baseIn := in` with `baseIn.Claims = maps.Clone(simClaims)` before the `Decide` simulation loop and call `Queue(baseIn)` at line 161. Add a test case in `z-nile/go/internal/cmd/work/queuefacts_test.go` asserting that a unit held only via `liveHints` appears in `facts.Skipped` with `Category: "held"`.
Erred: zz-execute
Upstream: none

### F4 [medium] Missing unit test coverage for security/error boundaries in `queue.go`, `trail.go`, `live` pause/resume, and `release --owner-release` `agentenv` refusal, plus swallowed error in `savePausedState`
Where: `z-nile/go/internal/web/queue.go`, `z-nile/go/internal/web/trail.go`, `z-nile/go/internal/cmd/release/release.go:265-269`, `z-nile/go/internal/livecmd/engine.go:52-64`
Evidence: None of `queue_test.go`, `trail_test.go`, `live_test.go`, `release_test.go`, or `boundcmd_test.go` were added or updated (all listed in Design `Touched modules`). Specifically, no test anywhere in the repo or `acceptance/` exercises: (a) `zn release <id> --owner-release` refusing a set `agentenv.All()` variable with exit 2 (Behavioural Rule R3); (b) symlinked `queue.json` or `trail.log` (`O_NOFOLLOW`), >4 MiB `queue.json`, corrupt/unknown-field/wrong-version `queue.json`, or >64 KiB / >200-line `trail.log` truncation (Behavioural Rule R4); or (c) `live.Core` `pause`/`resume` persistence and `Restore` / `ownKinds` enforcement (Behavioural Rule R6). Additionally, `savePausedState` (`engine.go:63`) discards errors with `_ = fsx.ReplaceFile(...)`, violating `zz-arch` Rule 2 ("errors returned and never swallowed").
Critique: Untested security guards (`agentenv.All()` refusal, `O_NOFOLLOW`, size caps) and swallowed persistence errors can silently regress without any failing test.
Consequences: Returning `error` from `savePausedState` lets `RunControl` surface a 500 error if `<liveDir>/paused.json` cannot be persisted rather than falsely reporting `200 OK`; unit tests in `internal/web`, `internal/live`, and `internal/cmd/release` must call `t.Parallel()` (or note `// serial:` per `internal/modtest`).
Recommendation: Return the error from `savePausedState` in `z-nile/go/internal/livecmd/engine.go` and check it in `RunControl`; add focused parallel unit tests in `internal/web/queue_test.go`, `internal/web/trail_test.go`, `internal/live/live_test.go`, and `internal/cmd/release/release_test.go` covering `agentenv.All()` exit-2 refusal, `O_NOFOLLOW` symlink rejection, size/line caps, bad JSON/version handling, and `live.Core` pause/resume restore.
Erred: zz-execute
Upstream: zz-arch

### F5 [low] Duplicate paint calls, double `RefreshQueue` on owner release, and unused exported helpers (`code-simplify`)
Where: `z-nile/app/live.js:4138-4141,4542-4545`, `z-nile/go/internal/cmd/release/release.go:246-253`, `z-nile/go/internal/cmd/livefacts/queuefacts.go:120-123`, `z-nile/go/internal/cmd/work/queuefacts.go:294`
Evidence: `z-nile/app/live.js` calls `paintRunControlsSlot(); paintSidepaneRunSlot();` twice consecutively in both `paintGod` (lines 4138–4141) and `clearOwnerToken` (lines 4542–4545). `release.go:248-251` calls `board.RefreshThemesAndUnits` (which already invokes `livefacts.RefreshQueue` inside `board.refreshFacts`) and then immediately calls `livefacts.RefreshQueue` a second time, doubling git work on every owner release. `livefacts.ReplaceQueueFile` and `work.RefreshQueueFromInput` are exported with zero callers anywhere in the repository.
Critique: Duplicate DOM repaints and redundant `workread.Collect` git passes add unnecessary work and dead surface area.
Consequences: Removing duplicate calls and unused `ReplaceQueueFile` has no behavioral impact; `RefreshQueueFromInput` can either be wired into `work next` / `work queue` (as Design §2 intended) or removed if unused.
Recommendation: Deduplicate the `paintRunControlsSlot()` / `paintSidepaneRunSlot()` calls (and fix indentation at lines 4107, 5227, 5271) in `z-nile/app/live.js`, drop the redundant `livefacts.RefreshQueue` call in `release.go:refreshOwnerFacts`, remove dead `livefacts.ReplaceQueueFile`, and either wire `RefreshQueueFromInput` in `work` or remove it.
Erred: zz-execute
Upstream: none

## Acceptance audit
Acceptance audit: f0566 pass — acceptance/godview-run-controls.test.mjs (G6, G7: minimal selector and harness querySelector adaptations preserving AC3 invariants)
Acceptance audit: f0566 pass — acceptance/workers_claims_spawn_test.go (G8, G9, G10: minimal throwaway-fixture environment adaptations copying fence.sh and adding .gitignore and idea-review-001.md while preserving AC2 invariants)

## Code mode checks
- **Correctness**: `./zn check f0566` passed (proof-cache hit `a3374498cdcf`), `node --test acceptance/godview-run-controls.test.mjs` passed (1/1), `./zn promote-check R0552` passed, and all static stages of `z-nile/check.sh --affected` (`format`, `lint`, `skills`, `hooks`, `agents parity`, `app page`, `gofmt`, `go vet`, `go build`) passed (`go test` in this outer sandbox was refused by `signal-jail` because nested `sandbox-exec` is unavailable, matching `handoff.md`). Functional gaps found in F1, F2, F3.
- **Sequestration**: `check.sh` untouched; `Overrides:` unchanged; `acceptance/watch.txt` added by `finish`; the two modified acceptance files are covered by `--step build` guesses `G6`–`G10` in `guesses.md` and pass audit above.
- **Weak tests**: F4 (missing unit tests for `agentenv.All()` refusal, `O_NOFOLLOW`/size-cap/truncation edge cases, and `live.Core` pause/resume).
- **Design adherence**: F1 (`work next` pause wiring omitted), F2 (`QF.open` toggle and Running river-card claim badges omitted).
- **Architecture rules**: `internal/web` stays free of `os/exec` and `.trackers/` reads; `go.mod` stays stdlib-only; `gofmt`/`go vet` clean; `savePausedState` swallows errors (F4).
- **Performance**: ETag/304 on `/api/queue` and `/api/trail/<id>`, bounded 64 KiB / 200-line tail, bounded 2s trail poll cleared on close; minor redundant `RefreshQueue` and duplicate DOM repaints in F5.
- **Repository safety**: Pass. All new HTTP file reads use `O_NOFOLLOW|O_NONBLOCK` with size caps and zero path leaks; `boundcmd` strengthened for `--owner-release`; `cachepaths.luau` adds one read-only entry; no guards weakened; fixtures stay in `t.TempDir()`.
- **Lessons**: `[gate] lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`; checked `./zn lessons --for R0552 --diff --mode final --when build --full`.
- **Ruling line**: None added in diff.
- **Bounded commands**: Pass. `SpawnWorker` uses `Setsid: true` with an owned reaper goroutine per Design §4 / G4; no unbounded probes or loops.
- **Regressions & Overrides**: `Overrides: z-nile/tests/acceptance/f0630/godview.test.mjs (c0780), z-nile/tests/acceptance/c0705/narrowed.spec.luau (c0780)` matches the only promoted specs referencing `god.run-controls` / `god.sidepane-run`, and `c0780` is already landed on `origin/main`.
- **Mutants**: `[gate] mutants = "suspended"` on `origin/main:z-nile/settings.toml`.
- **Avoid list & Taste**: Checked `taste.md` and project Avoid lists; zero violations (one God View, Go stdlib-only, zero purple, worst contrast 5.72).
- **Unreviewed design check (`f0566`)**: `f0566` (`risk: normal`) has no `design-review-NNN.md`; Design covers Problem/Solution/2026-12-15 Scope decision, Producer/Consumer/Lifecycle Matrix, and Overrides. No `Level:` raise needed.

## Judged criteria (final mode)
- none (f0566 defines no Judged criteria; OC1 is Observed)

Verdict: changes
