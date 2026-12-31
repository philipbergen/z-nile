# Trace: R0609

Commit: 1e5ce7fa639d4ba7aee69e6bb803dd3177b5bb48

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0850:P1: Live UI daemon automatically execs/restarts into the latest znlive binary and reloads open browser tabs when zn is rebuilt | .trackers/z-nile/issues/active/f0850/f0850.md:44-109 | .trackers/z-nile/issues/active/f0850/check.sh:18-21 | z-nile/go/internal/livecmd/reexec.go:26-280, z-nile/go/internal/livecmd/serve.go:349-413, z-nile/go/internal/web/web.go:431-437, z-nile/app/live.js:8560-8579 |
| f0850:AC1: binary replacement execs into the new binary with the same PID, drains SSE, preserves port and state, and advertises a new build | .trackers/z-nile/issues/active/f0850/f0850.md:45-96 | .trackers/z-nile/issues/active/f0850/check.sh:18 | z-nile/go/internal/livecmd/reexec.go:26-280, z-nile/go/internal/livecmd/serve.go:138-186,349-413,507-521, z-nile/go/internal/web/web.go:394-437 |
| f0850:AC2: dynamically enabled HTTP app survives exec on the same port without persisting owner tokens, lock stays held, and HTTP-off daemons stay HTTP-off | .trackers/z-nile/issues/active/f0850/f0850.md:56-88 | .trackers/z-nile/issues/active/f0850/check.sh:19 | z-nile/go/internal/livecmd/appd.go:296-335,394-458, z-nile/go/internal/livecmd/serve.go:138-158,354-409, z-nile/go/internal/livecmd/reexec.go:50-262 |
| f0850:AC3: replacing the binary with a non-executable file exits cleanly without hanging or leaking lock/state files (writes `snapshot.json`, removes `<state>/http` and the Unix socket file, releases `<state>/lock`) | .trackers/z-nile/issues/active/f0850/f0850.md:48,74-88 | .trackers/z-nile/issues/active/f0850/check.sh:20 | z-nile/go/internal/livecmd/reexec.go:26-47,263-270, z-nile/go/internal/livecmd/serve.go:360-413,507-521, z-nile/go/internal/livecmd/appd.go:434-446 |
| f0850:AC4: live.js reloads once when a reconnected SSE hello event reports a different build, without elevating privileges or storing tokens | .trackers/z-nile/issues/active/f0850/f0850.md:98-108 | .trackers/z-nile/issues/active/f0850/check.sh:21 | z-nile/app/live.js:4982,5099,8517,8559-8583 |
| f0850:AC5: none | .trackers/z-nile/issues/active/f0850/f0850.md:218-219 | .trackers/z-nile/issues/active/f0850/check.sh:18-21 | z-nile/go/internal/livecmd/reexec.go:26-280 |
| f0850:AC6: OC1: With a browser tab open on the live UI (`./zn app`), rebuild `zn` / `znlive` after a Go change and confirm the daemon stays on the same PID and port and the tab reloads automatically onto the new version without manually re-running `./zn app`. | .trackers/z-nile/issues/active/f0850/f0850.md:221-222 | .trackers/z-nile/issues/active/f0850/check.sh:18-21 | z-nile/go/internal/livecmd/reexec.go:26-280, z-nile/go/internal/livecmd/serve.go:349-413, z-nile/go/internal/livecmd/client.go:396,408, z-nile/app/live.js:8560-8583 |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js | f0850:P1, f0850:AC4, f0850:AC6 |
| z-nile/go/cmd/znlive/znlive_test.go | f0850:AC1, f0850:AC3 |
| z-nile/go/internal/livecmd/appd.go | f0850:P1, f0850:AC1, f0850:AC2, f0850:AC3 |
| z-nile/go/internal/livecmd/client.go | f0850:P1, f0850:AC6 |
| z-nile/go/internal/livecmd/reexec.go | f0850:P1, f0850:AC1, f0850:AC2, f0850:AC3 |
| z-nile/go/internal/livecmd/reexec_test.go | f0850:AC1, f0850:AC2, f0850:AC3 |
| z-nile/go/internal/livecmd/serve.go | f0850:P1, f0850:AC1, f0850:AC2, f0850:AC3, f0850:AC6 |
| z-nile/go/internal/web/web.go | f0850:P1, f0850:AC1, f0850:AC4 |
| z-nile/go/internal/web/web_test.go | f0850:AC1, f0850:AC4 |
| z-nile/tests/tooling/app-live.node.js | f0850:AC4 |
