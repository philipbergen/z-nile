# Trace: R0587

Commit: bce8b887fce05ad1ade56669384ea7fffc2a4ee8

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0836:P1: Add zn approve --dry-run and require agents to verify it before asking the owner to run zn approve | .trackers/z-nile/issues/active/f0836/f0836.md:39 | .trackers/z-nile/issues/active/f0836/check.sh:67 | z-nile/go/internal/cmd/approve/dryrun.go:139 |
| f0836:AC1: `zn approve --dry-run <id>` exits 0 and prints the exact `zn approve` (or `--publish`) command across backlog `origin/main`, `prep` worktree, `pending-main`, `origin-layer`, and already-approved targets with zero file, `HEAD`, ref, `FETCH_HEAD`, or browser side effects | .trackers/z-nile/issues/active/f0836/f0836.md:62 | .trackers/z-nile/issues/active/f0836/check.sh:67 | z-nile/go/internal/cmd/approve/dryrun.go:139 |
| f0836:AC2: `zn approve --dry-run <id>` exits non-zero and prints the exact blocker read-only for missing/non-ready design, open-list/missing `check.sh`, missing `git config user.name`, uncommitted contract/explainer/provenance changes, detached or wrong branch, dirty active raft worktree, invalid/missing explainer HTML, unparseable `approval.md`, open rework, staged-only prep, compaction staleness, remote drift (`origin/main`, layer/branch, higher remote layer), and behind/non-fast-forward branch | .trackers/z-nile/issues/active/f0836/f0836.md:88 | .trackers/z-nile/issues/active/f0836/check.sh:68 | z-nile/go/internal/cmd/approve/dryrun.go:440 |
| f0836:AC3: `zn approve --dry-run` resolves active issues accurately (local raft worktree vs `origin-layer` vs missing worktree), runs acceptance summary and commit-order (`PostApprovalEdits`) plus `approval: both` post-code checks requiring re-approval, handles multi-ID batches reporting all failures, and refuses incompatible flags or raft scopes | .trackers/z-nile/issues/active/f0836/f0836.md:95 | .trackers/z-nile/issues/active/f0836/check.sh:69 | z-nile/go/internal/cmd/approve/dryrun.go:631 |
| f0836:AC4: Agents (including `ZN_DISPATCH=1`, `ZN_APPROVE_SESSION`, `CLAUDECODE`, `ANTIGRAVITY_AGENT`, and non-TTY callers) may run `zn approve --dry-run` in both `zn guard-bash` (`boundcmd`) and `zn approve`, while mutating `zn approve` forms (including `--dry-run --publish`, `--dry-run --apply`, `--note --dry-run`, `-- --dry-run`, `unset CLAUDECODE`, and bare `zn approve`) remain strictly refused | .trackers/z-nile/issues/active/f0836/f0836.md:99 | .trackers/z-nile/issues/active/f0836/check.sh:70 | z-nile/go/internal/boundcmd/boundcmd.go:307 |
| f0836:AC5: `AGENTS.md`, `z-nile/skills/zz-rules/SKILL.md`, and `z-nile/skills/z-approve/SKILL.md` require running `zn approve --dry-run <ids>` and observing exit 0 before asking the owner to run `zn approve`, and `zn approve --help` / `zn --help` document `--dry-run` | .trackers/z-nile/issues/active/f0836/f0836.md:103 | .trackers/z-nile/issues/active/f0836/check.sh:71 | z-nile/go/cmd/zn/main.go:120 |
| f0836:AC6: Go formatting (`gofmt -l`), `go vet ./...`, `sigguard`, touched Go package tests, and `c0692`/`c0713`/`f0339` doc checks pass | .trackers/z-nile/issues/active/f0836/f0836.md:187 | .trackers/z-nile/issues/active/f0836/check.sh:72 | z-nile/go/internal/cmd/approve/dryrun_test.go:19 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0836:AC5 |
| z-nile/go/internal/boundcmd/boundcmd.go | f0836:P1, f0836:AC4 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | f0836:AC4, f0836:AC6 |
| z-nile/go/internal/cmd/approve/approve.go | f0836:P1, f0836:AC1, f0836:AC3, f0836:AC4, f0836:AC5 |
| z-nile/go/internal/cmd/approve/batch.go | f0836:AC3, f0836:AC5 |
| z-nile/go/internal/cmd/approve/dryrun.go | f0836:P1, f0836:AC1, f0836:AC2, f0836:AC3 |
| z-nile/go/internal/cmd/approve/dryrun_test.go | f0836:AC1, f0836:AC2, f0836:AC3, f0836:AC6 |
| z-nile/go/internal/cmd/approve/walk.go | f0836:AC3, f0836:AC5 |
| z-nile/go/internal/cmd/guardbash/guardbash_test.go | f0836:AC4, f0836:AC6 |
| z-nile/go/internal/cmd/stateutil/render.go | f0836:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__refused.txt | f0836:AC5, f0836:AC6 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__walk.txt | f0836:AC5, f0836:AC6 |
