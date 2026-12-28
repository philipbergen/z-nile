## 2026-12-27, c0839, step
### Decided and why
- Narrowed `z-nile/templates`, `z-nile/vendor`, and `z-nile/skills` in `WatchedScripts()` and updated matching `// affected:` comments; `TestOutsideReadsAreWatched` passes.
- Stopped immediately without finishing the layer because `origin/main` is red: `TestLiveSpecsWatchEveryGoSource` fails in `internal/modtest` because `live-cli.watch.txt` does not list `z-nile/go/internal/cmd/finish/preserve_approval.go` (present on `origin/main`).

### Done and left
- Done: narrowed `WatchedScripts()` for `z-nile/vendor/marked.umd.js`, `z-nile/templates/board.html`, `z-nile/templates/raft/check.sh`, and `z-nile/skills/z-design/checklists`; updated `// affected:` comments in `board_test.go`, `sync_test.go`, `raftcheck_test.go`, and `matrix_test.go`; added `TestSelectNarrowedWatchedScripts` in `goaffected_test.go`.
- Left: update `TestSelectNarrowedWatchedScripts` expectations for `internal/cmd/sync` (propagated from `cmd/zn` via `RuntimeEdges()`), finish c0839 once `origin/main` is green (`TestLiveSpecsWatchEveryGoSource` fixed).

### Key files
- `z-nile/go/internal/goaffected/goaffected.go`
- `z-nile/go/internal/goaffected/goaffected_test.go`
- `z-nile/go/internal/cmd/board/board_test.go`
- `z-nile/go/internal/cmd/sync/sync_test.go`
- `z-nile/go/internal/raftcheck/raftcheck_test.go`
- `z-nile/go/internal/cmd/skills/matrix_test.go`

### Tried and failed
- `cd z-nile/go && go test ./internal/modtest ./internal/goaffected` failed with exit 1: `TestLiveSpecsWatchEveryGoSource: live-cli.watch.txt does not name: z-nile/go/internal/cmd/finish/preserve_approval.go` (pre-existing on `origin/main`).
- `TestSelectNarrowedWatchedScripts` initially omitted `./internal/cmd/sync` for `cmd/zn` paths; `RuntimeEdges()["cmd/zn"]` adds `internal/cmd/sync`.
