# Trace: R0351

Commit: 22f52ea5e77aa18e33488138757279ea88dd898f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0702:P1: Eliminate slow git archive + git add -A double export in stagegate.audited() | .trackers/z-nile/issues/active/c0702/c0702.md:68 | .trackers/z-nile/issues/active/c0702/check.sh:40 | z-nile/go/internal/cmd/stagegate/stagegate.go:973 |
| c0702:AC1: `stagegate.Audit` invokes no `git archive`, `git init`, `git add`, or `tar` and creates no temp directory in `home` | .trackers/z-nile/issues/active/c0702/c0702.md:68 | .trackers/z-nile/issues/active/c0702/check.sh:40 | z-nile/go/internal/cmd/stagegate/stagegate.go:973 |
| c0702:AC2: `stagegate.Audit` matches exported `audit.RunAudit` and `audit.Membership` across error, clean, special-path, tree-SHA, and fail-closed cases | .trackers/z-nile/issues/active/c0702/c0702.md:45 | .trackers/z-nile/issues/active/c0702/check.sh:41 | z-nile/go/internal/cmd/audit/audit.go:309 |
| c0702:AC3: `stagegate.Audit` on the real repository `HEAD~1..HEAD` completes in under 5 seconds with zero timeout failures | .trackers/z-nile/issues/active/c0702/c0702.md:113 | .trackers/z-nile/issues/active/c0702/check.sh:42 | z-nile/go/internal/gitx/batch.go:125 |
| c0702:AC4: `z-nile/go` is gofmt-, vet-, and sigguard-clean and `gitx`, `audit`, `stagegate`, `land`, `dispatch`, and `modtest` suites pass | .trackers/z-nile/issues/active/c0702/c0702.md:109 | .trackers/z-nile/issues/active/c0702/check.sh:43 | z-nile/go/internal/cmd/stagegate/stagegate.go:973 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/audit/audit.go | c0702:P1, c0702:AC2, c0702:AC4 |
| z-nile/go/internal/cmd/audit/tree_test.go | c0702:AC2, c0702:AC4 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | c0702:P1, c0702:AC1, c0702:AC2, c0702:AC3, c0702:AC4 |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go | c0702:AC2, c0702:AC4 |
| z-nile/go/internal/gitx/batch.go | c0702:P1, c0702:AC1, c0702:AC3, c0702:AC4 |
| z-nile/go/internal/gitx/batch_oids_test.go | c0702:AC3, c0702:AC4 |
