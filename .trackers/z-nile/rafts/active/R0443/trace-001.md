# Trace: R0443

Commit: 499ad6a17d7709bbe069436f194150a2e60f5c4a

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0753:P1: Apply defaultAutostartRefusal in livecmd client.go so sandboxed workers never autostart znlive with can_sandbox=false |  |  |  |
| d0753:AC1: sandboxed client refuses cold default-dir autostart without creating state directory or spawning daemon |  |  |  |
| d0753:AC2: named fixture state directory still autostarts under sandbox and answers write op |  |  |  |
| d0753:AC3: warm default-dir dial succeeds under sandbox and unsandboxed host still autostarts cold default dir |  |  |  |
| d0753:AC4: internal/livecmd and internal/modtest pass gofmt, go vet, cmd/sigguard, and go test -count=1 |  |  |  |
| d0753:AC5: none |  |  |  |
| d0753:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/review3_test.go |  |
| z-nile/go/internal/livecmd/client.go |  |
| z-nile/go/internal/livecmd/client_autostart_test.go |  |
