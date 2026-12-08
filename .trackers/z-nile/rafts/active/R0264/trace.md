# Trace: R0264

Commit: a424ee70f75c8e03f01e8da279574ee9a88bb040

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0520:P1: Wave 1 (c0447): Port core Go foundation packages (projects, store, frontmatter, proc/fsx, gitx, publish) |  |  |  |
| c0520:AC1: `z-nile/go/internal/projects` parses `z-nile/projects.toml` (literal `'...'` strings, basic `"..."` strings with escape validation, and strict `[[project]]` table scoping) and resolves project roots, homes, `InDir`, `HomeOf`, `PromotedDir`, `AcceptanceRoots`, `FolderOf`, `ShapeOK`, `RootProject`, `Load`, and `At` natively with exact parity to `z-nile/engine/projects.luau` (cross-checked against `lune run z-nile/roots -- --projects` while `z-nile/roots.luau` exists, and directly against `z-nile/projects.toml` always), rejecting malformed/ambiguous TOML and unknown keys; package unit tests pass. |  |  |  |
| c0520:AC2: `z-nile/go/internal/frontmatter` and `z-nile/go/internal/store` parse and serialize `---`-delimited YAML frontmatter losslessly, reject malformed/ambiguous frontmatter, and read, list, and resolve issue (`[fdc]NNNN`) and raft (`RNNNN`) items under `.trackers/<proj>/{issues,rafts}` with error and lookup parity to `z-nile/engine/store.luau` without modifying existing live-layer `store.go`; package unit tests pass. |  |  |  |
| c0520:AC3: `z-nile/go/internal/proc` and `z-nile/go/internal/fsx` enforce process-group wall-clock timeouts (TERM then KILL after 2s grace, exit 124 on timeout, exit 123 on starter exit), format `wall=... cpu=...` timing, enforce exclusive `flock` queue locking (exit 75 when held), perform `O_EXCL/O_NOFOLLOW` sibling-temp-file atomic replacement (replacing symlinks without following them and refusing real directories), and compute SHA-256 digests; package unit tests pass. |  |  |  |
| c0520:AC4: `z-nile/go/internal/gitx` and `z-nile/go/internal/publish` execute plumbing commits (`mktree`, `commit-tree`, `update-ref`) without touching the index, working tree, or `HEAD`, perform worktree `add`, `list`, `remove`, and `prune`, and enforce the `origin/main` compare-and-swap push/retry loop and allowed-path/move/edit/counter guards against temporary local git repositories; package unit tests pass. |  |  |  |
| c0520:AC5: `z-nile/go` stays standard-library-only (`go.mod` has no `require` directives, zero CGO imports), passes `gofmt -l`, `go vet ./...`, and exported-identifier doc-comment checks (`zz-arch` Rule 2) across all 7 foundation packages, and preserves live-layer `store.go` and `livecmd` non-regression. |  |  |  |
| c0520:AC6: none |  |  |  |
| c0520:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/frontmatter/frontmatter.go |  |
| z-nile/go/internal/frontmatter/frontmatter_test.go |  |
| z-nile/go/internal/fsx/fsx.go |  |
| z-nile/go/internal/fsx/fsx_test.go |  |
| z-nile/go/internal/gitx/gitx_test.go |  |
| z-nile/go/internal/gitx/plumbing.go |  |
| z-nile/go/internal/gitx/worktree.go |  |
| z-nile/go/internal/proc/bounded.go |  |
| z-nile/go/internal/proc/flock.go |  |
| z-nile/go/internal/proc/proc_test.go |  |
| z-nile/go/internal/proc/timing.go |  |
| z-nile/go/internal/projects/projects.go |  |
| z-nile/go/internal/projects/projects_test.go |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/publish/publish.go |  |
| z-nile/go/internal/publish/publish_test.go |  |
| z-nile/go/internal/store/tracker.go |  |
| z-nile/go/internal/store/tracker_test.go |  |
