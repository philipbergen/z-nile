# Trace: R0443

Commit: 499ad6a17d7709bbe069436f194150a2e60f5c4a

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0753:P1: Apply defaultAutostartRefusal in livecmd client.go so sandboxed workers never autostart znlive with can_sandbox=false | .trackers/z-nile/issues/active/d0753/d0753.md:50 | .trackers/z-nile/issues/active/d0753/check.sh:55 | z-nile/go/internal/livecmd/client.go:23 |
| d0753:AC1: sandboxed client refuses cold default-dir autostart without creating state directory or spawning daemon | .trackers/z-nile/issues/active/d0753/d0753.md:67 | .trackers/z-nile/issues/active/d0753/check.sh:55 | z-nile/go/internal/livecmd/client.go:198 |
| d0753:AC2: named fixture state directory still autostarts under sandbox and answers write op | .trackers/z-nile/issues/active/d0753/d0753.md:81 | .trackers/z-nile/issues/active/d0753/check.sh:56 | z-nile/go/internal/livecmd/client.go:198 |
| d0753:AC3: warm default-dir dial succeeds under sandbox and unsandboxed host still autostarts cold default dir | .trackers/z-nile/issues/active/d0753/d0753.md:77 | .trackers/z-nile/issues/active/d0753/check.sh:57 | z-nile/go/internal/livecmd/client.go:155 |
| d0753:AC4: internal/livecmd and internal/modtest pass gofmt, go vet, cmd/sigguard, and go test -count=1 | .trackers/z-nile/issues/active/d0753/d0753.md:144 | .trackers/z-nile/issues/active/d0753/check.sh:58 | z-nile/go/internal/livecmd/client.go:147 |
| d0753:AC5: none | .trackers/z-nile/issues/active/d0753/d0753.md:154 | .trackers/z-nile/issues/active/d0753/check.sh:55 | z-nile/go/internal/livecmd/client.go:23 |
| d0753:AC6: none | .trackers/z-nile/issues/active/d0753/d0753.md:157 | .trackers/z-nile/issues/active/d0753/check.sh:55 | z-nile/go/internal/livecmd/client.go:23 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/review3_test.go | d0753:AC1, d0753:AC3 |
| z-nile/go/internal/livecmd/client.go | d0753:P1, d0753:AC1, d0753:AC2, d0753:AC3, d0753:AC4 |
| z-nile/go/internal/livecmd/client_autostart_test.go | d0753:P1, d0753:AC1, d0753:AC2, d0753:AC3, d0753:AC4 |
