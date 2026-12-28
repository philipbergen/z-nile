# Trace: R0552

Commit: 1dc733aeba07e80961190d823c274e5e7d65e9bd

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0566:P1: The Workers view in `z-nile/app/live.js` renders a simulated queue panel alongside live workers instead of real `./zn work` ordering. |  |  |  |
| f0566:P2: Silent or expired worker claims are hidden from `#/workers`. |  |  |  |
| f0566:P3: Operators must run terminal commands to release an orphaned claim or spawn an additional background `z-work` worker. |  |  |  |
| f0566:S1: Replace the simulated queue panel on `#/workers` with real `./zn work` queue and next-pick ordering facts refreshed over SSE. |  |  |  |
| f0566:S2: Display worker liveness alongside silent and expired claims on `#/workers`. |  |  |  |
| f0566:S3: Add an owner-authenticated `POST /api/claims/release` endpoint to release an orphaned preparing claim or stop an active raft back to backlog. |  |  |  |
| f0566:S4: Add an owner-authenticated `#/workers` action that launches a detached background `./zn work` worker process on the host. |  |  |  |
| f0566:AC1: Pure queue facts (`BuildQueueFacts`, `ClassifyClaim`), `livefacts.RefreshQueue`, daemon pause state (`live.Core` + `<liveDir>/paused.json`), `release --owner-release` (`refs/zn/state/status` CAS), `boundcmd` PreToolUse refusal, `internal/web` isolation, and Go hygiene (`gofmt`, `go vet`, stdlib-only `go.mod`) pass. |  |  |  |
| f0566:AC2: End-to-end `GET /api/queue`, `GET /api/state` (additive `silent`/`lost_since`/`paused`/`paused_units`), `GET /api/trail/<id>` (bounded tail, no path leaks, ETag/`304`), `POST /api/claims/release`, `POST /api/workers/spawn`, and `POST /api/run/control` pass against real built `zn` and `znlive` binaries in an isolated fixture. |  |  |  |
| f0566:AC3: God View Control Center UI deletes `<script data-mock="god.run-controls">` and `<script data-mock="god.sidepane-run">` from `z-nile/app/index.html`, registers both live in `live.js`, renders live queue ordering, silent/expired claims, `Start`/`Stop`/`Pause`/`Resume`, claim recovery, detached worker spawn, and streaming `trail.log` tail in the Running band and Item Sidepane, handles `409`/`401`/read-only cleanly, passes WCAG 2.1 AA with zero purple and zero storage/cookie identifiers, and keeps all God View regressions green. |  |  |  |
| f0566:AC4: `z-nile/skills/zz-rules/SKILL.md` documents the new endpoints and `--owner-release`, `acceptance/` contains zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` passes. |  |  |  |
| f0566:AC5: none |  |  |  |
| f0566:AC6: OC1: In a human terminal, run `./zn app --owner --open`, open God View, verify `god.run-controls` and `god.sidepane-run` show live queue ordering, pause/resume/start/stop controls, silent/expired claim badges, and streaming `trail.log` output in both light and dark themes, launch a detached `./zn work` worker, and release a test orphaned preparing claim. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/go/cmd/zn/queue_wire.go |  |
| z-nile/go/internal/boundcmd/boundcmd.go |  |
| z-nile/go/internal/cmd/board/board.go |  |
| z-nile/go/internal/cmd/livefacts/queuefacts.go |  |
| z-nile/go/internal/cmd/release/release.go |  |
| z-nile/go/internal/cmd/work/queuefacts.go |  |
| z-nile/go/internal/cmd/work/queuefacts_test.go |  |
| z-nile/go/internal/live/core.go |  |
| z-nile/go/internal/live/ops.go |  |
| z-nile/go/internal/live/types.go |  |
| z-nile/go/internal/livecmd/appd.go |  |
| z-nile/go/internal/livecmd/engine.go |  |
| z-nile/go/internal/livecmd/owner_test.go |  |
| z-nile/go/internal/livecmd/serve.go |  |
| z-nile/go/internal/web/actions.go |  |
| z-nile/go/internal/web/actions_test.go |  |
| z-nile/go/internal/web/approvals.go |  |
| z-nile/go/internal/web/approvals_test.go |  |
| z-nile/go/internal/web/queue.go |  |
| z-nile/go/internal/web/trail.go |  |
| z-nile/go/internal/web/web.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
| z-nile/tests/tooling/app-page-harness.js |  |
