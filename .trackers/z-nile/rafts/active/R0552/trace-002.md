# Trace: R0552

Commit: 906d14dea3dfec8f4b897b78ba77b9000cf6c892

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0566:P1: The Workers view in `z-nile/app/live.js` renders a simulated queue panel alongside live workers instead of real `./zn work` ordering. | .trackers/z-nile/issues/active/f0566/f0566.md:104 | .trackers/z-nile/issues/active/f0566/check.sh:44 | z-nile/app/live.js:4741 |
| f0566:P2: Silent or expired worker claims are hidden from `#/workers`. | .trackers/z-nile/issues/active/f0566/f0566.md:104 | .trackers/z-nile/issues/active/f0566/check.sh:43 | z-nile/go/internal/cmd/work/queuefacts.go:39 |
| f0566:P3: Operators must run terminal commands to release an orphaned claim or spawn an additional background `z-work` worker. | .trackers/z-nile/issues/active/f0566/f0566.md:135 | .trackers/z-nile/issues/active/f0566/check.sh:43 | z-nile/go/internal/livecmd/engine.go:380 |
| f0566:S1: Replace the simulated queue panel on `#/workers` with real `./zn work` queue and next-pick ordering facts refreshed over SSE. | .trackers/z-nile/issues/active/f0566/f0566.md:117 | .trackers/z-nile/issues/active/f0566/check.sh:44 | z-nile/go/internal/web/queue.go:110 |
| f0566:S2: Display worker liveness alongside silent and expired claims on `#/workers`. | .trackers/z-nile/issues/active/f0566/f0566.md:164 | .trackers/z-nile/issues/active/f0566/check.sh:44 | z-nile/go/internal/web/web.go:272 |
| f0566:S3: Add an owner-authenticated `POST /api/claims/release` endpoint to release an orphaned preparing claim or stop an active raft back to backlog. | .trackers/z-nile/issues/active/f0566/f0566.md:135 | .trackers/z-nile/issues/active/f0566/check.sh:43 | z-nile/go/internal/cmd/release/release.go:260 |
| f0566:S4: Add an owner-authenticated `#/workers` action that launches a detached background `./zn work` worker process on the host. | .trackers/z-nile/issues/active/f0566/f0566.md:148 | .trackers/z-nile/issues/active/f0566/check.sh:43 | z-nile/go/internal/livecmd/engine.go:460 |
| f0566:AC1: Pure queue facts (`BuildQueueFacts`, `ClassifyClaim`), `livefacts.RefreshQueue`, daemon pause state (`live.Core` + `<liveDir>/paused.json`), `release --owner-release` (`refs/zn/state/status` CAS), `boundcmd` PreToolUse refusal, `internal/web` isolation, and Go hygiene (`gofmt`, `go vet`, stdlib-only `go.mod`) pass. | .trackers/z-nile/issues/active/f0566/f0566.md:104 | .trackers/z-nile/issues/active/f0566/check.sh:42 | z-nile/go/internal/cmd/work/queuefacts.go:96 |
| f0566:AC2: End-to-end `GET /api/queue`, `GET /api/state` (additive `silent`/`lost_since`/`paused`/`paused_units`), `GET /api/trail/<id>` (bounded tail, no path leaks, ETag/`304`), `POST /api/claims/release`, `POST /api/workers/spawn`, and `POST /api/run/control` pass against real built `zn` and `znlive` binaries in an isolated fixture. | .trackers/z-nile/issues/active/f0566/f0566.md:148 | .trackers/z-nile/issues/active/f0566/check.sh:43 | z-nile/go/internal/web/actions.go:577 |
| f0566:AC3: God View Control Center UI deletes `<script data-mock="god.run-controls">` and `<script data-mock="god.sidepane-run">` from `z-nile/app/index.html`, registers both live in `live.js`, renders live queue ordering, silent/expired claims, `Start`/`Stop`/`Pause`/`Resume`, claim recovery, detached worker spawn, and streaming `trail.log` tail in the Running band and Item Sidepane, handles `409`/`401`/read-only cleanly, passes WCAG 2.1 AA with zero purple and zero storage/cookie identifiers, and keeps all God View regressions green. | .trackers/z-nile/issues/active/f0566/f0566.md:164 | .trackers/z-nile/issues/active/f0566/check.sh:44 | z-nile/app/live.js:4857 |
| f0566:AC4: `z-nile/skills/zz-rules/SKILL.md` documents the new endpoints and `--owner-release`, `acceptance/` contains zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` passes. | .trackers/z-nile/issues/active/f0566/f0566.md:320 | .trackers/z-nile/issues/active/f0566/check.sh:45 | z-nile/go/cmd/zn/queue_wire.go:1 |
| f0566:AC5: none | .trackers/z-nile/issues/active/f0566/f0566.md:322 | .trackers/z-nile/issues/active/f0566/check.sh:42 | z-nile/app/live.js:4741 |
| f0566:AC6: OC1: In a human terminal, run `./zn app --owner --open`, open God View, verify `god.run-controls` and `god.sidepane-run` show live queue ordering, pause/resume/start/stop controls, silent/expired claim badges, and streaming `trail.log` output in both light and dark themes, launch a detached `./zn work` worker, and release a test orphaned preparing claim. | .trackers/z-nile/issues/active/f0566/f0566.md:326 | .trackers/z-nile/issues/active/f0566/check.sh:44 | z-nile/app/live.js:4741 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0566:AC3 |
| z-nile/app/live.js | f0566:P1, f0566:S1, f0566:S2, f0566:AC3, f0566:AC6 |
| z-nile/go/cmd/zn/queue_wire.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/boundcmd/boundcmd.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/board/board.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/livefacts/queuefacts.go | f0566:S1, f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/release/release.go | f0566:P3, f0566:S3, f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/release/release_test.go | f0566:AC1 |
| z-nile/go/internal/cmd/stateutil/livesnapshot.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/work/queuefacts.go | f0566:P1, f0566:P2, f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/work/queuefacts_test.go | f0566:AC1 |
| z-nile/go/internal/cmd/work/work.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/work/workerlive.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/work/workpick.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/cmd/work/workwalk.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/live/core.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/live/live_test.go | f0566:AC1 |
| z-nile/go/internal/live/ops.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/live/types.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/livecmd/appd.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/livecmd/engine.go | f0566:P3, f0566:S3, f0566:S4, f0566:AC1, f0566:AC2 |
| z-nile/go/internal/livecmd/owner_test.go | f0566:AC1 |
| z-nile/go/internal/livecmd/serve.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/web/actions.go | f0566:S3, f0566:S4, f0566:AC1, f0566:AC2 |
| z-nile/go/internal/web/actions_test.go | f0566:AC1 |
| z-nile/go/internal/web/approvals.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/web/approvals_test.go | f0566:AC1 |
| z-nile/go/internal/web/queue.go | f0566:S1, f0566:AC1, f0566:AC2 |
| z-nile/go/internal/web/queue_test.go | f0566:AC1 |
| z-nile/go/internal/web/trail.go | f0566:AC1, f0566:AC2 |
| z-nile/go/internal/web/trail_test.go | f0566:AC1 |
| z-nile/go/internal/web/web.go | f0566:S2, f0566:AC1, f0566:AC2 |
| z-nile/tests/lib/cachepaths.luau | f0566:AC1 |
| z-nile/tests/tooling/app-page-harness.js | f0566:AC3 |
