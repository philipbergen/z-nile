# Trace: R0351

Commit: 22f52ea5e77aa18e33488138757279ea88dd898f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0702:P1: Eliminate slow git archive + git add -A double export in stagegate.audited() |  |  |  |
| c0702:AC1: `stagegate.Audit` invokes no `git archive`, `git init`, `git add`, or `tar` and creates no temp directory in `home` |  |  |  |
| c0702:AC2: `stagegate.Audit` matches exported `audit.RunAudit` and `audit.Membership` across error, clean, special-path, tree-SHA, and fail-closed cases |  |  |  |
| c0702:AC3: `stagegate.Audit` on the real repository `HEAD~1..HEAD` completes in under 5 seconds with zero timeout failures |  |  |  |
| c0702:AC4: `z-nile/go` is gofmt-, vet-, and sigguard-clean and `gitx`, `audit`, `stagegate`, `land`, `dispatch`, and `modtest` suites pass |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/audit/audit.go |  |
| z-nile/go/internal/cmd/audit/tree_test.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go |  |
| z-nile/go/internal/gitx/batch.go |  |
| z-nile/go/internal/gitx/batch_oids_test.go |  |
