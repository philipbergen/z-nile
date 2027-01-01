# Trace: R0612

Commit: 3e4e87026cf7f76dc54d705ecf5ee61aad07b10d

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0880:P1: Retry transient index.lock in zn approve and roll back written approval.md/provenance.md on failure | .trackers/z-nile/issues/active/d0880/d0880.md:52 | .trackers/z-nile/issues/active/d0880/check.sh:47, .trackers/z-nile/issues/active/d0880/check.sh:48, .trackers/z-nile/issues/active/d0880/check.sh:49 | z-nile/go/internal/cmd/approve/index_lock.go:117, z-nile/go/internal/cmd/approve/approve.go:775, z-nile/go/internal/cmd/approve/batch.go:883 |
| d0880:AC1: `work.record` and `commitWorktreeBatch` retry transient `index.lock` contention with bounded backoff and succeed when the lock clears. | .trackers/z-nile/issues/active/d0880/d0880.md:62 | .trackers/z-nile/issues/active/d0880/check.sh:47 | z-nile/go/internal/cmd/approve/index_lock.go:47, z-nile/go/internal/cmd/approve/approve.go:775, z-nile/go/internal/cmd/approve/batch.go:883 |
| d0880:AC2: `work.record` and `commitWorktreeBatch` preserve stale `index.lock`, roll back written/created `approval.md` and `provenance.md` on failure, and leave the worktree clean for retry. | .trackers/z-nile/issues/active/d0880/d0880.md:65 | .trackers/z-nile/issues/active/d0880/check.sh:48 | z-nile/go/internal/cmd/approve/index_lock.go:93, z-nile/go/internal/cmd/approve/index_lock.go:146 |
| d0880:AC3: `work.record` and `commitWorktreeBatch` unstage target paths via `git reset HEAD --` and restore/remove files when `git commit` fails after `git add`. | .trackers/z-nile/issues/active/d0880/d0880.md:66 | .trackers/z-nile/issues/active/d0880/check.sh:49 | z-nile/go/internal/cmd/approve/index_lock.go:150, z-nile/go/internal/cmd/approve/index_lock.go:158 |
| d0880:AC4: Go hygiene passes (`gofmt`, `go vet`, `sigguard`, and `./internal/cmd/approve` + `./internal/modtest` tests). | .trackers/z-nile/issues/active/d0880/d0880.md:128 | .trackers/z-nile/issues/active/d0880/check.sh:50 | z-nile/go/internal/cmd/approve/index_lock_test.go:18 |
| d0880:AC5: none | .trackers/z-nile/issues/active/d0880/d0880.md:131 | .trackers/z-nile/issues/active/d0880/check.sh:50 | z-nile/go/internal/cmd/approve/index_lock.go:117 |
| d0880:AC6: none | .trackers/z-nile/issues/active/d0880/d0880.md:134 | .trackers/z-nile/issues/active/d0880/check.sh:50 | z-nile/go/internal/cmd/approve/index_lock.go:117 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve.go | d0880:P1, d0880:AC1, d0880:AC2, d0880:AC3 |
| z-nile/go/internal/cmd/approve/batch.go | d0880:P1, d0880:AC1, d0880:AC2, d0880:AC3 |
| z-nile/go/internal/cmd/approve/index_lock.go | d0880:P1, d0880:AC1, d0880:AC2, d0880:AC3 |
| z-nile/go/internal/cmd/approve/index_lock_test.go | d0880:AC4 |
